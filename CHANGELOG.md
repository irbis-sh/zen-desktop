# Changelog

## v0.32.0

### What's New

* **Zen moves to the menu bar on macOS**
  When you close the window, Zen now stays in the menu bar instead of the Dock. To go back to the Dock, turn off Settings > App > Show in menu bar. Thanks to @vonsofh and @ThisIsJeron for building this, and @poubelle28 and @tesreo for suggesting it!
* **See whether protection is on**
  The menu bar or tray icon now changes when protection is off: the shield becomes an outline on macOS, and turns grey on Windows and Linux. The menu also says whether protection is on, and now uses the language you chose in the app. Thanks to @ThisIsJeron!
* **Fixed ads and empty spaces coming back after the first visit**
  Some sites use a service worker, a script that handles page loads in the background. On those sites, Zen hid page elements and ran scriptlets only on your first visit. It now does so every time. Thanks to @Azur-Mrodfr for reporting this, and @mukulkatewa for the fix!
* **Turning Zen off takes effect immediately**
  Browsers that kept their connections open, such as Safari, could still be filtered after you turned Zen off. Zen now closes all connections when it stops.
* **Fixed blocked links in Safari**
  Opening some sites from a search result or another site, such as Sentry, showed Zen's block page. They now open normally. As part of this fix, `$third-party` rules no longer apply on whole page loads, including through redirects and pop-ups.
* **App routing fixes**
  * The options now say "Filter" instead of "Proxy". With "Filter only selected apps", traffic from other apps may still pass through Zen, but Zen doesn't filter it.
  * That option now works for apps that use the system's networking, such as Safari on macOS, PowerShell on Windows and some GNOME apps. Before, Zen didn't filter them even if you selected them.
  * On macOS, selecting Mail or another app that shows web content now applies to that content too.
* **Connection fixes**
  * When a connection to a server failed, some requests could hang for several minutes. They now fail right away, so the browser can retry.
  * On Linux, requests could hang for three minutes after you connected to a VPN. Zen now gives up on a dead connection after 30 to 45 seconds.
  * Zen could show an error when a server sent an empty response. This is fixed.
* **More filter rules work**
  * Added the `$denyallow` modifier.
  * Fixed several bugs in the `json-prune`, `json-prune-fetch-response`, `json-prune-xhr-response`, `prevent-fetch`, `prevent-xhr` and `no-topics` scriptlets.
  * The `nowebrtc` scriptlet no longer causes errors on pages that use WebRTC. Thanks to @jensrot!
* **Windows shortcuts for your account only**
  The installer used to add Zen's shortcuts for everyone on the PC, although only the user who installed Zen could use them. It now adds them just for you. Uninstalling Zen also removes its settings and logs again. In-app updates don't change existing shortcuts or the uninstaller, so if you need the fix just run the new installer once. Thanks to @lazymonkey2 for reporting this!
* Other minor bugfixes and improvements.

### New Contributors
* @mukulkatewa made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/937
* @jensrot made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/938
* @ThisIsJeron made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/941

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.31.2...v0.32.0

## v0.31.2

### What's New

* **Homebrew stops offering the same update**
  Zen v0.31.1 shipped with the wrong version, 0.30.1, in its bundle metadata. As a result, Homebrew kept offering to upgrade Zen from 0.31.1 to 0.31.1. Run `brew upgrade` once more to get v0.31.2 and stop the loop. Thanks to @xXSalamanderXx for reporting this!
* **Fixed a memory leak**
  Each time you turned Zen off and on again, it held on to up to about 10 MB of memory it no longer needed, until you quit the app. This is fixed.
* Other minor bugfixes and improvements.

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.31.1...v0.31.2

## v0.31.1

### What's New

* **TikTok videos play again**
  We fixed an issue that was preventing TikTok videos from playing with Zen on.
* **Zen starts on older Linux PCs again**
  Zen v0.30.0 didn't start on some Linux PCs, mostly ones with older processors, and showed "CPU ISA level is lower than required". This is fixed. If you updated to v0.30.0 and Zen no longer starts, you'll need to reinstall it manually. Thanks to u/backoffu for reporting this!

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.30.0...v0.30.1

## v0.30.0

### What's New

* **Encrypted DNS**
  Zen can now encrypt its DNS queries with DNS over HTTPS. Choose Quad9, Cloudflare, Google, OpenDNS or your own server under Settings > DNS.
  The setting is experimental and off by default, so please try it out and tell us how it went. See [our blog post](https://irbis.sh/blog/introducing-support-for-doh/) for more details.
* **Protection against CNAME cloaking**
  Some sites use DNS (CNAME) records to make a third-party tracking server look like part of the site, so filter rules for that server's domain don't match. With encrypted DNS on, Zen checks these records and blocks matching requests.
* **More filter rules work**
  * Added the `set-cookie`, `set-cookie-reload`, `trusted-set-cookie` and `trusted-set-cookie-reload` scriptlets. Cookie notice lists use them to dismiss banners by saving an answer in advance.
  * Fixed the `set-constant` scriptlet, which set numbers as text and set the wrong value for promises. Its alias, `set`, now works too.
  * `$jsonprune` rules that write `$` as `\$` now load. This adds rules that remove ads from data sent by Prime Video, Pluto TV and MSN. Thanks to @LucasM4r!
  * The `$domain`, `$third-party` and `$method` modifiers now also work in rules that change responses. Thanks to @prascli!
* **Faster filtering**
  Zen now checks requests against the filter lists about three times faster.
* **Connection fixes**
  Zen could lose the first message on a WebSocket connection, which live chats and similar features use. On plain HTTP sites, blocked requests returned a page of raw text, and redirects made by Zen didn't work. All three are fixed.
* **Tidier folders on Linux**
  Zen's files were unnecessarily spread over multiple folders. They now stay in one `zen` folder. Zen deletes the old folders when it updates. Thanks to @samzorn for reporting this, and @ohdonny and @BUTTER-BEAR for the details!
* **Readable config file**
  `config.json` is now indented, so it's easier to read and edit by hand. Thanks to @viesloxy!
* Other minor bugfixes and improvements.

### New Contributors
* @prascli made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/881
* @viesloxy made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/906

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.29.0...v0.30.0

## v0.29.0

### What's New

* **Fixed garbled text on non-UTF-8 sites**
  Zen used to convert every page it modified to UTF-8. Some sites use other encodings, such as some Chinese and Japanese forums. On those sites, this garbled the page text and replies you posted. Zen now keeps each page's original encoding. Thanks to @cmhdream and u/WittyWanderer420 for reporting this!
* **Szia!**
  Zen is now available in Hungarian, thanks to @gellert234-dev!
* **Filter rule fixes**
  Zen sometimes applied filter rules to the wrong kinds of requests. It now matches rules to requests the same way uBlock Origin and AdGuard do. As a result, tracking parameters are now also removed from links you click, and rules meant only for page loads no longer affect other requests.
  If you wrote your own `@@...$document` rule to unblock a site, it now unblocks only the page itself, not the rest of the site's content. To unblock everything, use `@@||example.com^` instead. The block page's "Allow" button already does this.
* **Lower memory use**
  Zen now uses about 12 MB less memory with the default filter lists.
* Other minor bugfixes and improvements.

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.28.0...v0.29.0

## v0.28.0

### What's New

* **Translated block and error pages**
  Before, the block page and the error pages Zen shows when a site fails to load were always in English. They now use the language you chose in the app.
* **Exception rule fixes**
  Filter lists often allow something on just one site, with a rule like `@@||moatads.com^$script,domain=nascar.com`. Zen ignored most of these rules unless a block rule had exactly the same modifiers, which was incorrect behaviour. Zen now applies them the same way uBlock Origin and AdGuard do.
* **Lower memory use**
  Zen now uses about 60 MB less memory with the default filter lists.
* **Security update**
  Zen is now built with Go 1.27.3, which rejects certificates issued through compromised intermediate CAs (CVE-2026-111943). Your system's certificate store should already reject them, but this adds a second check.
* Other minor bugfixes and improvements.

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.27.1...v0.28.0

## v0.27.1

  ## What's New
  
  * **Self-updates now work on systems with multiple partitions**
    Updates failed if Zen was installed on a different drive or partition from the system's temporary folder. This is now fixed. Thanks to @unpacman for reporting!
  * Other minor bugfixes and performance improvements.
  
  Thank you for using Zen!
  
  **Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.27.0...v0.27.1

## v0.27.0

### What's New

* **Fewer bot checks and block pages**
  Some sites, such as Etsy and Yelp, use bot-detection services that sometimes mistook Zen's connections for bot traffic and showed a block page. Zen now mimics your browser's TLS fingerprint, so these pages load normally. Thanks to @ThisIsJeron for reporting this!
* **More accurate filter lists**
  Zen now understands the `!#if` blocks in filter lists and loads only the rules that apply to Zen. AdGuard Base and AdGuard Spyware now load from AdGuard's Windows builds, which are made for proxy-based blockers like Zen. Before, Zen loaded about 5,000 rules meant for iOS, Safari and Android.
* **Lower memory use**
  Zen now uses about 60 MB less memory with the default filter lists.
* Other minor bugfixes and improvements.

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.26.0...v0.27.0

## v0.26.0

### What's New

* **Hardware-backed CA key**
  A new experimental setting under Settings > Advanced stores Zen's root CA private key in the Secure Enclave on macOS or the TPM on Windows. The key can't be copied off the device, even by malware. We recommend turning the setting on for most people, so please try it out and tell us how it went. See [the documentation](https://docs.irbis.sh/docs/zen/explanation/hardware-ca-key/) for more details.
* **NixOS support**
  Zen now runs on NixOS. You can build it from source with the new Nix flake. See the [installation guide](https://docs.irbis.sh/docs/zen/how-to/install-nix/). Thanks to @ohdonny for requesting this, and @BUTTER-BEAR for extensive help with testing!
* **Lower memory use**
  With various optimisations, Zen now uses about 45 MB less memory with the default filter lists.
* **Restart after update keeps your state**
  The "Restart" button shown after an update now reopens the window and turns the proxy back on if it was running. Before, Zen could come back hidden in the tray (if it had been started on login), or with the proxy off.
* **Fixed Firefox ignoring Zen after Stop/Start**
  Firefox cached the proxy configuration file, so after a Stop and Start in Zen it kept using the old proxy address. This is now fixed.
* **`$all` rules now block page loads**
  Rules with the `$all` modifier now also block pages you open directly, the same way `$document` rules do.
* **Harder for sites to detect Zen**
  Zen's injected scripts no longer add global polyfills or put `scriptlets` and `extendedCSS` properties on `window`. Pages are less likely to break, and anti-adblock scripts have fewer signs to look for.
* Other minor bugfixes and improvements.

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.25.1...v0.26.0

## v0.25.1

### What's New

* **No more Firefox local network prompts**
  Firefox recently introduced [local network access control](https://support.mozilla.org/en-US/kb/control-personal-device-local-network-permissions-firefox), which asks for permission when a page connects to a local device. Zen loaded its injected page assets from 127.0.0.1, which triggered the prompt and blamed the site for a connection Zen was actually making. These assets are now served via a fake hostname, so the prompt no longer appears.
* **Framework upgrade**
  Upgraded Wails to v2.14.0, fixing a crash on Windows when downloading the WebView2 runtime.

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.25.0...v0.25.1

## v0.25.0

### What's New

* **Xin chào!**
  Zen's UI is now available in Vietnamese. Thanks to @vuanhvu11982!
* **Fixed proxy start for non-admin macOS accounts**
  Pressing "Start" failed on standard (non-admin) macOS accounts with a "Command requires admin privileges" error, because `networksetup` refused to run without elevation. Zen now elevates these commands when needed, so starting the proxy prompts for admin approval instead of failing. Thanks to @stevehartwell for reporting the issue!
* **Linux installation script**
  A new `install.sh` script installs and uninstalls Zen across Linux distributions, automating the manual process of downloading and extracting a portable binary. See the README for usage. Thanks to @ohdonny!
* **Fixed Linux autostart**
  Zen was writing its autostart entry to `~/.config` instead of `~/.config/autostart`, so "Start on login" had no effect. The entry is now created in the correct directory, with a migration that fixes existing installs on upgrade. Thanks to @yofukashino!
* **More reliable filter list updates**
  Filter list fetching now survives slow or unreliable connections. Downloads are retried with backoff, updates are requested conditionally to save bandwidth, and Zen falls back to the last known-good list instead of losing protection when a fetch fails outright.
* **Friendly error page on failed page loads**
  Browser navigations that fail at the proxy now show a readable error page instead of a broken connection.
* **Proxy performance improvements**
  Long-lived connections (SSE, long polling) are no longer cut off by a fixed request timeout, idle connection limits were raised, and outbound connections now close cleanly on shutdown.
* **Other improvements**
  Faster process lookups on Linux via kernel Netlink queries instead of `/proc` parsing (thanks @LucasM4r!), and the Rules help button now points to Zen's new documentation site.

### New Contributors
* @vuanhvu11982 made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/760
* @yofukashino made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/769

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.24.1...v0.25.0

## v0.24.1

### What's New

* **Scriptlet fixes**
  Fixed a couple of bugs that stopped some scriptlet rules from working, which could let ads and trackers through on certain sites. The affected rules now behave as written.

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.24.0...v0.24.1

## v0.24.0

### What's New
* **Linux app starts again without `libayatana-appindicator3`**
  Since `v0.23.0`, Zen failed to launch on Linux systems that didn't have AppIndicator installed, quitting with a shared-library loading error. Zen now loads the system tray library at runtime instead of linking it at build time, so the app starts whether or not the library is present. If you ran into this after updating, see the troubleshooting guide: https://docs.irbis.sh/docs/zen/how-to/troubleshoot/#zen-wont-start-after-updating-to-v0230
* **`important` modifier**
  Zen now supports the `important` rule modifier. An important rule wins over regular exception rules, and only an important exception rule can cancel it. Thanks to @LucasM4r!
* **`ping` content-type modifier**
  Rules can now match hyperlink auditing (ping) requests with the `ping` content-type modifier. Thanks to @LucasM4r!
* **Noop modifiers**
  Zen now accepts noop modifiers (`_`) in rules and ignores them during parsing, which improves compatibility with filter lists. Thanks to @kamalovk!

### New Contributors
* @LucasM4r made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/726

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.23.0...v0.24.0

## v0.23.0

### What's New

* **Linux system tray support**
  Zen now sits in the system tray on Linux in supported desktop environments. Closing the window minimizes Zen to the tray and keeps the proxy running instead of shutting it down. Thanks to @ohdonny!
* **こんにちは！**
  Zen's UI is now available in Japanese, thanks to @AI-Avalon!
* **WebSocket filtering**
  WebSocket traffic can now be matched and blocked. Additionally, Zen now recognizes the `$websocket` content type modifier. Thanks to @inflame-ue!
* **More reliable content-type matching**
  Content-type rules now match against the `Content-Type` response header, not only the `Sec-Fetch-Dest` request header. These rules now work more consistently, especially with non-browser apps. Thanks to @Mirwinli!
* **Separate PAC port setting**
  Settings > Advanced now has a field for the PAC proxy port. Useful for apps that do not respect system proxy settings automatically and need to be configured to use Zen manually.
* **Other improvements**
  Tightened the scope of generated certificates (thanks @inflame-ue!), fixed a resource leak when the proxy fails to start (thanks @Mirwinli!), improved filtering accuracy (thanks @Mirwinli!), and made other internal improvements to the filtering engine.

### New Contributors
* @Mirwinli made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/700
* @AI-Avalon made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/696
* @inflame-ue made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/717

Thank you for using Zen!

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.22.0...v0.23.0

## v0.22.0

### What's New

* **Regular-expression rule support**
  Zen now supports regexp rules. This improves compatibility with filter lists that use regexp patterns to match dynamic tracking and ad URLs.
* **Fixed allowlisting for hosts rules**
  The "Allow" button on "Blocked by Zen" pages now works correctly when the block was caused by a hosts-style rule such as `0.0.0.0 example.net`.
* **Fixed macOS service compatibility**
  HTTPS exclusions were updated to fix sign-in and calling issues with Apple Messages and FaceTime. Thanks to @rishiskhare for reporting the issue!
* **Removed a stale built-in filter lists**
  An outdated Polish anti-adblock list has been removed from the configuration. Thanks to @qorexdevs for the contribution!
* **UI polish**
  The header and filter lists now use cleaner divider styling for a more consistent look.

### New Contributors
* @qorexdevs made their first contribution in https://github.com/irbis-sh/zen-desktop/pull/682

Thank you for using Zen!

**Full changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.21.1...v0.22.0

## v0.21.1

### What's New

This is a hotfix for `0.21.0`, which had an incorrect version number in the file manifest.

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.21.0...v0.21.1

## v0.21.0

### What's New
- **App allow- and block-listing**
  The new **"App routing"** setting gives you the ability to choose which apps should use Zen's proxy. It gives you the ability to exclude a developer tool which has trouble with proxying, a gaming app where you want maximum performance, or a browser with built-in ad-blocking.
- Other minor improvements.

**Full Changelog**: https://github.com/irbis-sh/zen-desktop/compare/v0.20.0...v0.21.0

## v0.20.0

### What's new
- **Process info in request logs**
  Request logs now show information about processes which initiated the request. This makes it easier to trace activity and understand which applications are responsible for specific traffic.
- **Merhaba!**
  Zen now speaks Turkish, thanks to @Wek1d! Want to contribute a new language or improve an existing one? Check out our contributing guidelines.
- More minor improvements.

### New contributors
- @Wek1d made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/641

**Full changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.19.2...v0.20.0

## v0.19.2

### What's New
- __Faster request matching__
  Optimised a bottleneck in the request matching engine that accounted for 10-15% of overall CPU usage. Browsing should feel a little snappier across the board.
- __macOS network permissions__
  Improved compatibility with the "Require an administrator password to access system-wide settings" option in macOS. Zen now correctly elevates privileged commands instead of failing.
- __macOS login item naming__
  Fixed macOS login items displaying the developer name instead of the app name – thanks to @ganeshmshetty!

### New Contributors
- @ganeshmshetty made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/627

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.19.1...v0.19.2

## v0.19.1

### What's New

This is a hotfix to v0.19.0.

- __Steam fix__
  This release fixes the "NO CONNECTION" issue in Steam.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.19.0...v0.19.1

## v0.19.0

### What's New

This is a performance-focused update with many improvements across the stack.

- Zen's proxy now speaks **HTTP/2** in addition to HTTP/1.1, for both inbound and outbound traffic. Thanks to @brycewray for initiating the conversation on this.
- The rule matching engine is **2x faster on average**, with more than **200x improvement on long URLs** (1,000+ characters). This particularly affected Google Meet and Google Chat – expect much improved loading times on these services.
- Extended CSS rule application now optimizes `:has`, `:not`, and `:is` pseudo-class evaluation when it can be run natively. Thanks to @krystian3w for advice along the way.
- Other minor improvements and bug fixes.

### New Contributors
- @LinaKACI-pro made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/603

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.18.1...v0.19.0

## v0.18.1

### What's New
- __Fixed self-updates__
  Self-updates were failing for some users due to a 20-second timeout that sometimes wasn't enough to download the update over GitHub's CDN. The timeout has been increased to fix this.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.18.0...v0.18.1

## v0.18.0

### What's New
- __no-doomscroll__
  Zen now ships with no-doomscroll – a set of filter lists that remove infinite feeds from social media websites, letting you use them without getting pulled into endless scrolling. You can enable them under Filter lists / Digital wellbeing. Learn more on the [no-doomscroll homepage](https://github.com/ZenPrivacy/filter-lists/blob/master/no-doomscroll/readme.md).
- Other minor improvements.

Thank you for using Zen!

__Full Changelog__: https://github.com/ZenPrivacy/zen-desktop/compare/v0.17.0...v0.18.0

## v0.17.0

### What's New

- __Support for the `!#include` directive in filter lists__
  This improves compatibility with a wider range of filter lists, including regional ones.
- __`:style()` extended CSS pseudo-class support__
  Zen is now even better at hiding unwanted elements on webpages.
- __Improved cache behavior__
  Injected page assets are no longer cached by browsers, so pages update instantly when you change the configuration or turn Zen off.
- __Improved Linux support__
  Added partial support for XFCE – thanks to @xoxorwr!
- Other bug fixes and performance improvements.

### New Contributors

- @xoxorwr made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/558

Thank you for using Zen!

__Full Changelog__: https://github.com/ZenPrivacy/zen-desktop/compare/v0.16.0...v0.17.0

## v0.16.0

### What's New
- __Performance improvements__
  We've optimized our filtering engine, with significant performance gains on long URLs.
- __Better UI__
  The application now includes a new logo and a new font, improving visual consistency across platforms, along with other minor UI refinements.
- __Better injection reliability__
  Improved handling of Content Security Policy (CSP) ensures that injections work more reliably across a wider range of sites. Thanks to @kasyap1234 for the contribution!
- __NSS trust store__
  The app now also installs the CA certificate into the NSS trust store. This notably improves the experience on Firefox – you're now less likely to encounter certificate errors on first launch. Thanks @donnykd for implementing this!
- __More reliable proxy on macOS__
  We've improved how the system proxy is configured on macOS, ensuring filtering remains active across all network interfaces. This also improves compatibility with various VPNs.
- Other minor improvements and bug fixes.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.15.4...v0.16.0

## v0.15.4

### What's New
- __File downloads fix__
  Fixed an issue that caused downloaded files to become corrupted. Thanks to @rugabunda for reporting it.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.15.3...v0.15.4

## v0.15.3

### What's New
- __Windows uninstaller fix__
  The uninstaller now automatically terminates any running instances of Zen, ensuring a complete removal.
- Other minor bug fixes.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.15.2...v0.15.3

## v0.15.2

### What's New
- **Hosts rules fix**
  Host style rules are now working as intended.
- Other minor bugfixes.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.15.1...v0.15.2

## v0.15.1

### What's New
This release fixes the "myRules is nil" error experienced during application startup. We apologize for the inconvenience.

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.15.0...v0.15.1

## v0.15.0

### What's New
- __Salut!__
  Zen now speaks French, thanks to @Armitryx! Want to contribute a new language or improve an existing one? Check out our contributing guidelines.
- Bug fixes and minor improvements.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.14.0...v0.15.0

## v0.14.0

### What's New

- **你好！**
  Zen now speaks Traditional Chinese, thanks to @lynda0214! Want to contribute a new language or improve an existing one? Check out our contributing guidelines.
- Minor stability improvements and bug fixes.

### New Contributors

- @lynda0214 made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/485

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.13.1...v0.14.0

## v0.13.1

### What's New

- **Default update policy fix**
  The default update policy is now set to automatic, ensuring users automatically receive the latest updates by default.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.13.0...v0.13.1

## v0.13.0

### What's New

- **Background update checks**
  Zen now periodically checks for updates in the background, ensuring you get the latest updates faster.
- **Interactive onboarding**
  A new smooth onboarding experience walks you through the initial app setup. Thanks to @kamalovk!
- **Memory optimization**
  Rules are now stored more efficiently, reducing the overall RAM usage. Thank you @lzap for help with the improvements!
- **KDE system proxy support**
  Zen now properly sets system proxy settings on KDE, which improves integration with the desktop environment. Thanks to @donnykd for implementing this feature!
- **Ciao!**
  Zen now speaks Italian, thanks to @davide-damico! Want to contribute a new language or improve an existing one? Check out our contributing guidelines.
- **More MITM exclusions**
  Thanks to @Speedauge, Zen now excludes more traffic from sensitive websites from proxying, improving the overall security of your system.
- **Extended CSS improvements**
  We're continuing to work on our extended CSS engine, bringing more stability and features.
- More minor improvements and bug fixes.

### New Contributors

- @davide-damico made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/454
- @lzap made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/458
- @Speedauge made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/481

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.12.0...v0.13.0

## v0.12.0

### What's New

- **Extended CSS**
  Zen now supports extended (procedural) CSS, enabling more powerful and comprehensive visual content blocking.
- **Block page**
  When a web page request is blocked, Zen now displays a dedicated block page, making it easier to review and unblock rules if needed.
- **CSP improvements**
  Fixed issues with Content Security Policy (CSP) modification and added support for patching inline styles, improving site compatibility while keeping everything secure.
- **macOS autostart fix**
  Resolved an issue where Zen's filtering wouldn't start automatically on macOS when launched at login.
- **Safer archive handling**
  Zen now uses Go's built-in security features to handle ZIP and TAR files more safely during updates, reducing the risk of path traversal issues. Thanks to @donnykd!
- Other bug fixes and small improvements.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.11.3...v0.12.0

## v0.11.3

### What's New

- **Fixed "Phishing URL Blocklist" format**
  Resolved an issue with the **Phishing URL Blocklist** that caused overly aggressive request blocking. Zen should now behave correctly when this list is enabled.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.11.2...v0.11.3

## v0.11.2

### What's New

- **Reduced memory consumption**
  Zen now uses about 10–15% less memory, thanks to work by @ilovelinabell.
- **你好！**
  Zen now speaks Chinese, thanks to @ccarstens! Want to contribute a new language or improve an existing one? Check out our contributing guidelines.
- **Start/stop button hotkey**
  You can now press **Space** to quickly start and stop the proxy. Thank you, @donnykd, for the contribution!
- **Single instance locking**
  Zen now keeps only a single instance of the application active, ensuring that it doesn't clutter your desktop. Thanks to @kasyap1234!
- **Windows binary signing**
  With the help of SignPath, Zen's Windows binaries are now signed with a certificate. Expect no more warnings during installation and fewer false antivirus flags.
- **Filter list buttons**
  You can now quickly copy and open filter lists in your browser. Thanks to @RustemMT for the contribution.
- Bug fixes and other small improvements.

### New Contributors

- @ccarstens made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/373
- @donnykd made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/372
- @ilovelinabell made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/350
- @kasyap1234 made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/381
- @BUTTER-BEAR made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/389
- @RustemMT made their first contribution in https://github.com/ZenPrivacy/zen-desktop/pull/397

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.11.1...v0.11.2

## v0.11.1

### What's New

- **CSP injection fix**
  Fixed an issue with script injection on some websites using `unsafe-inline` in their Content Security Policy. Zen now correctly avoids using `nonce`-based injection when it's incompatible, restoring functionality on affected sites.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.11.0...v0.11.1

## v0.11.0

### What's New

- **Clipboard sanitization**
  Some websites add tracking parameters (like utm_source and si) to URLs copied via their "Share" buttons. Zen now strips these trackers for your privacy. No more sneaky tracking when sharing content with your friends.
- **More reliable scriptlets injection**
  Zen can now inject scriptlets on more sites — including those with strict Content Security Policies (CSP) — ensuring our protections stay active without compromising your security.
- **Fixes to regional filter lists**
  Fixed a broken link to RU AdList and replaced the discontinued Icelandic filter list with its maintained Brave version.
- Bug fixes and other improvements.

Thank you for using Zen!

**Full Changelog**: https://github.com/ZenPrivacy/zen-desktop/compare/v0.10.1...v0.11.0

## v0.10.1

### What's New

- **Fixed Windows installer**:
  The Windows installer for the version 0.10.0 has unfortunately included the version of the app with its self-update capabilities disabled. If you're on Windows, not getting the prompt for this update, and missing the "Choose how updates are installed" option in the settings, please manually uninstall the app and download a newer version. We apologize for the inconvenience.
- **Proxy exclusions**:
  The list of proxy exclusions now includes more hosts. This fixes error with Apple Pay on macOS, the desktop ChatGPT app, and improves your security overall.
- **Homebrew**:
  The macOS app is now available on Homebrew. Go to our homepage, zenprivacy.net, to get the installation instructions.

### New Contributors

- @michaelthatsit made their first contribution in <https://github.com/ZenPrivacy/zen-desktop/pull/352>

Thank you for using Zen!

**Full Changelog**: <https://github.com/ZenPrivacy/zen-desktop/compare/v0.10.0...v0.10.1>

## v0.10.0

### What's New

- **Stronger content-blocking engine**

  - New rule modifiers: `jsonprune` and `remove-js-constant` enable detection-free YouTube ad-blocking.
  - New scriptlets: `prevent-setTimeout`, `prevent-setInterval`, `prevent-addEventListener`, `no-topics`, and `no-protected-audience`.
  - Improved filter list handling with on-disk caching and minor correctness/performance enhancements.

- **Fresh Light theme**
  Switch between dark and light modes to match your desktop or daylight.

- **Expanded language support**
  Сәлем! Hallo! Zen now speaks **Kazakh** and **German**. Want to contribute a new language or improve an existing one? Check out our contributing guidelines.

- **Enhanced security & supply chain hardening**

  - Automatic removal of Zen's root CA on Windows during uninstallation.
  - Build artifact attestation for improved supply-chain security.

- **UI & UX improvements**
  Donate button, a quick link to the changelog, disabled controls when the proxy is active, and more.

### New Contributors

- **@pulkitgarg04** – updated Hungarian filter list URL
- **@colinfrerichs** – config updates for v0.10.0

**Full Changelog**: [github.com/ZenPrivacy/zen-desktop/compare/v0.9.0...v0.10.0](https://github.com/ZenPrivacy/zen-desktop/compare/v0.9.0...v0.10.0)

## v0.9.0

### What's New

- **Multi-language support**: Zen now supports multiple languages, with more on the way. You can switch your preferred language in the settings. Huge thanks to @kamalovk for laying the groundwork for this feature.
- **Background self-updates**: Zen can now check for and apply updates automatically in the background at startup. You can enable this behavior in the settings.
- **Minimized startup**: When autostart is enabled on Windows, Zen now launches minimized to the system tray - keeping things quiet until you need them. Thanks to @Zanphar for the suggestion.
- **Scriptlet enhancements**: Numerous improvements to scriptlets, including new additions and stability upgrades to existing ones.
- **Internal filtering engine improvements**: The filtering engine now supports precise exceptions, which allows for more unwanted content to be blocked.
- **Higher resolution icons on Windows**: Zen now features sharper, high-resolution icons on Windows, thanks to @TobseF.
- **ARM64 builds for Linux**: Native ARM64 builds are now available for Linux users.
- **System proxy configuration via PAC**: Zen now configures the system proxy using a PAC file, resolving issues with networking in built-in Windows apps and improving overall security.
- **Join our Discord community**: We've launched a Discord server! Come say hi, share tips, and stay up to date with the latest on Zen: <https://discord.gg/jSzEwby7JY>. You'll also find the link on our website: <https://zenprivacy.net>.

### New Contributors

- @kamalovk made their first contribution: <https://github.com/ZenPrivacy/zen-desktop/pull/269>
- @TobseF made their first contribution: <https://github.com/ZenPrivacy/zen-desktop/pull/267>

**Full Changelog**: <https://github.com/ZenPrivacy/zen-desktop/compare/v0.8.0...v0.9.0>

## v0.8.0

### What's New

- **Performance Improvements**: We rewrote our proxy so that it no longer waits for the entire response before starting to pass data to the browser. Expect 1.5–2× improvements in page download times.
- Minor enhancements to content blocking and privacy preservation.

Thank you for using Zen!

**Full Changelog**: <https://github.com/ZenPrivacy/zen-desktop/compare/v0.7.2...v0.8.0>

## v0.7.2

### What's New

- **Character Encoding Fix**: Improved character encoding detection to handle websites with non-standard encodings more gracefully. Many thanks to @2372281891 for reporting the issue.

Thank you for using Zen!

**Full Changelog**: <https://github.com/ZenPrivacy/zen-desktop/compare/v0.7.1...v0.7.2>

## v0.7.1

### What's New

- **Navigator API Bug Fix**: Resolved a critical issue that impacted the stability of websites using the Navigator API.

Thank you for using Zen!

**Full Changelog**: <https://github.com/ZenPrivacy/zen-desktop/compare/v0.7.0...v0.7.1>

## v0.7.0

### What's New

- **Cosmetic Filtering**: Annoying and intrusive elements on webpages are now automatically blocked for a cleaner browsing experience.
- **JavaScript Rule Injection**: JS rules expand on scriptlets and offer advanced ad-blocking and privacy-preserving capabilities in the most complex cases.
- **Windows System Tray Icon Stability**: Resolved an issue where the tray icon could become unresponsive after prolonged use on Windows.
- Various stability improvements and bug fixes.

Happy 2025 and thank you for using Zen!

**Full Changelog**: <https://github.com/ZenPrivacy/zen-desktop/compare/v0.6.1...v0.7.0>

## v0.6.0

### What's New

- **Scriptlets**: Introducing scriptlets—advanced ad-blocking tool designed to handle cases where regular filtering is insufficient.
  - **First-Party Self-Update**: We've completely rewritten our self-updating system for improved stability. Future macOS updates will now be delivered seamlessly without requiring a reinstallation of the app. Special thanks to @AitakattaSora for implementing this feature.
  - **Custom Filter List Backup**: Advanced users can now easily back up and restore their custom filter lists. Many thanks to @Noahnut for your contribution.
  - **Rules Editor**: A new tab in the app allows you to add custom filter rules directly inside the app.
  - **Export Application Logs**: Logs are now written to disk, making it easier for the development team to diagnose and resolve issues. Thank you to @AitakattaSora for implementing this feature.
  - **Improved Linux Support**: The app now starts without errors on non-GNOME systems. You can now manually configure the HTTP proxy on a per-app basis if needed. Thanks to @AitakattaSora for this enhancement.
  - **Improved Windows Support**: The app now shuts down gracefully and resets the system proxy during system shutdown, preventing internet disruptions at startup.
  - Various stability improvements and bug fixes.

Warning: On macOS, the app will not function properly after the update. Please visit our homepage, [zenprivacy.net](https://zenprivacy.net), to manually download the latest version. Future updates will be delivered seamlessly.

Thank you for using Zen!

**Full Changelog**: <https://github.com/ZenPrivacy/zen-desktop/compare/v0.5.0...v0.6.0>
