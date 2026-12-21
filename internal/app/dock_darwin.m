#import <Cocoa/Cocoa.h>

void setDockIconVisible(bool visible) {
	[NSApp setActivationPolicy:visible ? NSApplicationActivationPolicyRegular : NSApplicationActivationPolicyAccessory];
}
