#import <AppKit/AppKit.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>

extern bool zenMenuBarShouldHideOnClose(uintptr_t handle);
extern void zenMenuBarQuit(uintptr_t handle);
extern char *zenMenuBarTitle(char *key);

static NSString *menuTitle(char *key) {
    char *text = zenMenuBarTitle(key);
    NSString *title = [NSString stringWithUTF8String:text];
    free(text);
    return title;
}

@interface ZenMenuBarActions : NSObject <NSMenuDelegate, NSWindowDelegate, NSApplicationDelegate>
@property(nonatomic) uintptr_t handle;
@property(nonatomic, retain) NSWindow *window;
@property(nonatomic, retain) id<NSWindowDelegate> windowDelegate;
@property(nonatomic, retain) id<NSApplicationDelegate> applicationDelegate;
- (void)openZen:(id)sender;
- (void)hideToMenuBar:(id)sender;
- (void)quitZen:(id)sender;
@end

static NSStatusItem *statusItem;
static NSMenu *statusMenu;
static ZenMenuBarActions *actions;
static NSMenuItem *hideItem;
static NSMenuItem *closeItem;

@implementation ZenMenuBarActions
- (BOOL)respondsToSelector:(SEL)selector {
    return [super respondsToSelector:selector] || [self.windowDelegate respondsToSelector:selector] ||
        [self.applicationDelegate respondsToSelector:selector];
}

- (id)forwardingTargetForSelector:(SEL)selector {
    if ([self.windowDelegate respondsToSelector:selector]) {
        return self.windowDelegate;
    }
    if ([self.applicationDelegate respondsToSelector:selector]) {
        return self.applicationDelegate;
    }
    return [super forwardingTargetForSelector:selector];
}

- (BOOL)windowShouldClose:(NSWindow *)window {
    if (zenMenuBarShouldHideOnClose(self.handle)) {
        [self hideToMenuBar:nil];
        return NO;
    }
    return [self.windowDelegate windowShouldClose:window];
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)hasVisibleWindows {
    if (app.activationPolicy == NSApplicationActivationPolicyAccessory ||
        (!hasVisibleWindows && !self.window.miniaturized)) {
        [self openZen:nil];
        return NO;
    }
    if ([self.applicationDelegate respondsToSelector:_cmd]) {
        return [self.applicationDelegate applicationShouldHandleReopen:app hasVisibleWindows:hasVisibleWindows];
    }
    return YES;
}

- (void)dealloc {
    [_window release];
    [_windowDelegate release];
    [_applicationDelegate release];
    [super dealloc];
}

- (void)statusClick:(NSStatusBarButton *)button {
    [self handleStatusClick:NSApp.currentEvent button:button];
}

- (void)handleStatusClick:(NSEvent *)event button:(NSStatusBarButton *)button {
    if (event.type == NSEventTypeRightMouseUp ||
        (event.type == NSEventTypeLeftMouseUp && (event.modifierFlags & NSEventModifierFlagControl))) {
        NSRect bounds = button.bounds;
        CGFloat bottom = button.isFlipped ? NSMaxY(bounds) : NSMinY(bounds);
        [statusMenu popUpMenuPositioningItem:nil atLocation:NSMakePoint(NSMinX(bounds), bottom) inView:button];
    } else {
        [self openZen:button];
    }
}

- (void)openZen:(id)sender {
    if (NSApp.activationPolicy != NSApplicationActivationPolicyRegular) {
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
    }
    [NSApp unhide:nil];
    if (self.window.miniaturized) {
        [self.window deminiaturize:nil];
    }
    [self.window makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];
}

- (void)hideToMenuBar:(id)sender {
    // Leave the Dock available when the status item is disabled.
    if (!statusItem.visible) {
        [NSApp hide:nil];
        return;
    }
    [self.window orderOut:nil];
    if (![NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory]) {
        [self.window orderFront:nil];
        [NSApp hide:nil];
    }
}

- (void)quitZen:(id)sender {
    zenMenuBarQuit(self.handle);
}

- (void)windowDidBecomeKey:(NSNotification *)notification {
    if (NSApp.activationPolicy == NSApplicationActivationPolicyAccessory) {
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
    }
    if ([self.windowDelegate respondsToSelector:@selector(windowDidBecomeKey:)]) {
        [self.windowDelegate windowDidBecomeKey:notification];
    }
}

- (void)windowMenuDidBeginTracking:(NSNotification *)notification {
    hideItem.title = menuTitle("menuBar.hide");
    closeItem.title = menuTitle("menuBar.close");
}

- (void)menuWillOpen:(NSMenu *)menu {
    menu.itemArray.firstObject.title = menuTitle("menuBar.open");
    menu.itemArray.lastObject.title = menuTitle("menuBar.quit");
}
@end

static void onMainThread(dispatch_block_t block) {
    if ([NSThread isMainThread]) {
        block();
    } else {
        dispatch_sync(dispatch_get_main_queue(), block);
    }
}

static void removeMenuBarItem(void) {
    if (statusItem != nil) {
        [statusMenu cancelTracking];
        [[NSStatusBar systemStatusBar] removeStatusItem:statusItem];
        [statusItem release];
        statusItem = nil;
        [statusMenu release];
        statusMenu = nil;
    }
}

static bool installMenuBarItem(const char *name, const void *icon, size_t iconLength) {
    statusItem = [[[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength] retain];
    NSStatusBarButton *button = statusItem.button;
    NSImage *image = [[[NSImage alloc] initWithData:[NSData dataWithBytes:icon length:iconLength]] autorelease];
    if (button == nil || image == nil) {
        removeMenuBarItem();
        return false;
    }

    NSString *appName = [NSString stringWithUTF8String:name];
    image.template = YES;
    button.image = image;
    button.toolTip = appName;
    [button setAccessibilityLabel:appName];
    button.target = actions;
    button.action = @selector(statusClick:);
    [button sendActionOn:NSEventMaskLeftMouseUp | NSEventMaskRightMouseUp];

    statusMenu = [NSMenu new];
    statusMenu.delegate = actions;
    statusMenu.autoenablesItems = NO;
    NSMenuItem *item = [statusMenu addItemWithTitle:menuTitle("menuBar.open") action:@selector(openZen:) keyEquivalent:@""];
    item.target = actions;
    [statusMenu addItem:[NSMenuItem separatorItem]];
    item = [statusMenu addItemWithTitle:menuTitle("menuBar.quit") action:@selector(quitZen:) keyEquivalent:@""];
    item.target = actions;
    return true;
}

static NSWindow *findMainWindow(void) {
    if (NSApp.mainWindow != nil) {
        return NSApp.mainWindow;
    }
    // StartHidden leaves Wails' window unshown, so AppKit has no main window yet.
    for (NSWindow *window in NSApp.windows) {
        if (window.delegate != nil && [window standardWindowButton:NSWindowCloseButton] != nil) {
            return window;
        }
    }
    return nil;
}

bool zenConfigureMenuBar(uintptr_t handle, const char *name, const void *icon, size_t iconLength, bool startHidden) {
    __block bool configured = false;
    onMainThread(^{
        NSWindow *window = findMainWindow();
        NSMenu *windowMenu = NSApp.windowsMenu ?: [NSApp.mainMenu itemWithTitle:@"Window"].submenu;
        if (window.delegate == nil || NSApp.delegate == nil || windowMenu == nil || actions != nil) {
            return;
        }
        actions = [ZenMenuBarActions new];
        actions.handle = handle;
        if (!installMenuBarItem(name, icon, iconLength)) {
            [actions release];
            actions = nil;
            return;
        }

        actions.window = window;
        actions.windowDelegate = window.delegate;
        actions.applicationDelegate = NSApp.delegate;
        window.delegate = actions;
        NSApp.delegate = actions;

        hideItem = [[NSMenuItem alloc] initWithTitle:menuTitle("menuBar.hide")
                                             action:@selector(hideToMenuBar:)
                                      keyEquivalent:@"M"];
        hideItem.target = actions;
        hideItem.keyEquivalentModifierMask = NSEventModifierFlagCommand | NSEventModifierFlagShift;
        [windowMenu addItem:hideItem];

        closeItem = [[NSMenuItem alloc] initWithTitle:menuTitle("menuBar.close")
                                              action:@selector(performClose:)
                                       keyEquivalent:@"w"];
        [windowMenu insertItem:closeItem atIndex:0];

        NSNotificationCenter *notifications = [NSNotificationCenter defaultCenter];
        [notifications addObserver:actions selector:@selector(windowMenuDidBeginTracking:)
                              name:NSMenuDidBeginTrackingNotification object:windowMenu];
        // Wails can show the window in response to a second launch before DOM ready.
        if (((startHidden && !window.visible && !window.miniaturized) || NSApp.hidden) &&
            zenMenuBarShouldHideOnClose(handle)) {
            [actions hideToMenuBar:nil];
        }
        configured = true;
    });
    return configured;
}

void zenShowWindow(void) {
    onMainThread(^{
        [actions openZen:nil];
    });
}

void zenDestroyMenuBar(void) {
    onMainThread(^{
        removeMenuBarItem();
        [[NSNotificationCenter defaultCenter] removeObserver:actions];
        [closeItem.menu removeItem:closeItem];
        [closeItem release];
        closeItem = nil;
        [hideItem.menu removeItem:hideItem];
        [hideItem release];
        hideItem = nil;
        NSApp.delegate = actions.applicationDelegate;
        actions.window.delegate = actions.windowDelegate;
        [actions release];
        actions = nil;
    });
}
