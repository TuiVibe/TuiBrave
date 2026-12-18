// Native macOS UI and system integration for TuiBrave.
// UI is built programmatically with AppKit; proxy settings are applied through
// SystemConfiguration and the CA is trusted through the Security framework /
// `security` CLI.

#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#import <Security/Security.h>
#import <SystemConfiguration/SystemConfiguration.h>
#include <stdlib.h>
#include <string.h>
#include <float.h>

#include "_cgo_export.h"

void tb_free_string(void *p) {
    free(p);
}

static char *tb_strdup(const char *s) {
    return strdup(s ? s : "");
}

static void tb_set_error(char **err, NSString *message) {
    if (err) {
        *err = strdup(message ? message.UTF8String : "unknown error");
    }
}

static NSString *tb_shell_quote(NSString *s) {
    return [NSString stringWithFormat:@"'%@'", [s stringByReplacingOccurrencesOfString:@"'" withString:@"'\\''"]];
}

static int tb_run_tool(NSArray<NSString *> *args, NSString **output, NSString **errOut) {
    NSTask *task = [[NSTask alloc] init];
    task.launchPath = args.firstObject;
    task.arguments = [args subarrayWithRange:NSMakeRange(1, args.count - 1)];
    NSPipe *pipe = [NSPipe pipe];
    task.standardOutput = pipe;
    task.standardError = pipe;
    @try {
        [task launch];
    } @catch (NSException *exception) {
        if (errOut) {
            *errOut = exception.reason ?: @"could not run tool";
        }
        return -1;
    }
    [task waitUntilExit];
    NSData *data = [[pipe fileHandleForReading] readDataToEndOfFile];
    NSString *text = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding] ?: @"";
    if (output) {
        *output = text;
    }
    if (errOut) {
        *errOut = text;
    }
    return task.terminationStatus;
}

static int tb_run_admin(NSString *command, NSString **errOut) {
    NSString *escaped = [command stringByReplacingOccurrencesOfString:@"\\" withString:@"\\\\"];
    escaped = [escaped stringByReplacingOccurrencesOfString:@"\"" withString:@"\\\""];
    NSString *script = [NSString stringWithFormat:@"do shell script \"%@\" with administrator privileges", escaped];
    return tb_run_tool(@[@"/usr/bin/osascript", @"-e", script], NULL, errOut);
}

// Try the command as the current user first; fall back to an administrator
// prompt when macOS refuses the change.
static int tb_run_proxy_command(NSString *command, char **err) {
    NSString *out = nil;
    int rc = tb_run_tool(@[@"/bin/sh", @"-c", command], NULL, &out);
    if (rc == 0) {
        return 0;
    }
    NSString *adminOut = nil;
    int adminRC = tb_run_admin(command, &adminOut);
    if (adminRC == 0) {
        return 0;
    }
    NSString *message = adminOut.length > 0 ? adminOut : out;
    if (message.length == 0) {
        message = @"could not update network proxy settings";
    }
    tb_set_error(err, [message stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet]);
    return adminRC != 0 ? adminRC : rc;
}

static NSString *tb_active_service_name(void) {
    SCPreferencesRef prefs = SCPreferencesCreate(NULL, CFSTR("TuiBrave"), NULL);
    if (!prefs) {
        return nil;
    }
    CFStringRef primary = NULL;
    SCDynamicStoreRef store = SCDynamicStoreCreate(NULL, CFSTR("TuiBrave"), NULL, NULL);
    if (store) {
        CFDictionaryRef ipv4 = SCDynamicStoreCopyValue(store, CFSTR("State:/Network/Global/IPv4"));
        if (ipv4) {
            CFTypeRef value = CFDictionaryGetValue(ipv4, CFSTR("PrimaryService"));
            if (value && CFGetTypeID(value) == CFStringGetTypeID()) {
                primary = CFRetain(value);
            }
            CFRelease(ipv4);
        }
        CFRelease(store);
    }

    SCNetworkServiceRef service = NULL;
    if (primary) {
        service = SCNetworkServiceCopy(prefs, primary);
        CFRelease(primary);
    }
    if (!service) {
        CFArrayRef services = SCNetworkServiceCopyAll(prefs);
        if (services) {
            CFIndex count = CFArrayGetCount(services);
            for (CFIndex i = 0; i < count; i++) {
                SCNetworkServiceRef candidate = (SCNetworkServiceRef)CFArrayGetValueAtIndex(services, i);
                if (SCNetworkServiceGetEnabled(candidate)) {
                    service = (SCNetworkServiceRef)CFRetain(candidate);
                    break;
                }
            }
            if (!service && count > 0) {
                service = (SCNetworkServiceRef)CFRetain(CFArrayGetValueAtIndex(services, 0));
            }
            CFRelease(services);
        }
    }
    NSString *name = nil;
    if (service) {
        CFStringRef cfName = SCNetworkServiceGetName(service);
        if (cfName) {
            name = [NSString stringWithString:(__bridge NSString *)cfName];
        }
        CFRelease(service);
    }
    CFRelease(prefs);
    return name;
}

static NSDictionary *tb_parse_proxy_output(NSString *text) {
    NSMutableDictionary *dict = [NSMutableDictionary dictionary];
    for (NSString *line in [text componentsSeparatedByCharactersInSet:NSCharacterSet.newlineCharacterSet]) {
        NSRange colon = [line rangeOfString:@":"];
        if (colon.location == NSNotFound) {
            continue;
        }
        NSString *key = [[line substringToIndex:colon.location] stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
        NSString *value = [[line substringFromIndex:colon.location + 1] stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceCharacterSet];
        if (key.length > 0) {
            dict[key] = value;
        }
    }
    return dict;
}

static NSDictionary *tb_read_proxy_state(NSString *service) {
    NSString *webText = nil;
    NSString *secureText = nil;
    tb_run_tool(@[@"/usr/sbin/networksetup", @"-getwebproxy", service], &webText, NULL);
    tb_run_tool(@[@"/usr/sbin/networksetup", @"-getsecurewebproxy", service], &secureText, NULL);
    NSDictionary *web = tb_parse_proxy_output(webText ?: @"");
    NSDictionary *secure = tb_parse_proxy_output(secureText ?: @"");
    return @{
        @"service": service ?: @"",
        @"webEnabled": @([web[@"Enabled"] isEqualToString:@"Yes"]),
        @"webServer": web[@"Server"] ?: @"",
        @"webPort": web[@"Port"] ?: @"0",
        @"secureEnabled": @([secure[@"Enabled"] isEqualToString:@"Yes"]),
        @"secureServer": secure[@"Server"] ?: @"",
        @"securePort": secure[@"Port"] ?: @"0",
    };
}

char *tb_sysproxy_snapshot(void) {
    @autoreleasepool {
        NSString *service = tb_active_service_name();
        if (service.length == 0) {
            return tb_strdup("");
        }
        NSDictionary *state = tb_read_proxy_state(service);
        NSData *data = [NSJSONSerialization dataWithJSONObject:state options:0 error:nil];
        NSString *encoded = data ? [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding] : @"";
        return tb_strdup(encoded.UTF8String);
    }
}

int tb_sysproxy_apply(const char *host, int port, char **err) {
    @autoreleasepool {
        if (err) {
            *err = NULL;
        }
        NSString *service = tb_active_service_name();
        if (service.length == 0) {
            tb_set_error(err, @"no active network service found");
            return 1;
        }
        NSString *hostStr = host ? [NSString stringWithUTF8String:host] : @"127.0.0.1";
        NSString *qService = tb_shell_quote(service);
        NSString *qHost = tb_shell_quote(hostStr);
        NSString *command = [NSString stringWithFormat:
            @"/usr/sbin/networksetup -setwebproxy %@ %@ %d && "
             "/usr/sbin/networksetup -setwebproxystate %@ on && "
             "/usr/sbin/networksetup -setsecurewebproxy %@ %@ %d && "
             "/usr/sbin/networksetup -setsecurewebproxystate %@ on",
            qService, qHost, port,
            qService,
            qService, qHost, port,
            qService];
        return tb_run_proxy_command(command, err);
    }
}

int tb_sysproxy_restore(const char *snapshot, char **err) {
    @autoreleasepool {
        if (err) {
            *err = NULL;
        }
        if (!snapshot || !*snapshot) {
            return 0;
        }
        NSData *data = [[NSString stringWithUTF8String:snapshot] dataUsingEncoding:NSUTF8StringEncoding];
        id obj = data ? [NSJSONSerialization JSONObjectWithData:data options:0 error:nil] : nil;
        if (![obj isKindOfClass:[NSDictionary class]]) {
            tb_set_error(err, @"invalid saved proxy snapshot");
            return 1;
        }
        NSDictionary *saved = (NSDictionary *)obj;
        NSString *service = [saved[@"service"] isKindOfClass:[NSString class]] ? saved[@"service"] : @"";
        if (service.length == 0) {
            return 0;
        }
        NSString *qService = tb_shell_quote(service);
        NSMutableArray<NSString *> *commands = [NSMutableArray array];

        if ([saved[@"webEnabled"] boolValue]) {
            NSString *server = saved[@"webServer"] ?: @"";
            NSString *port = saved[@"webPort"] ?: @"0";
            [commands addObject:[NSString stringWithFormat:@"/usr/sbin/networksetup -setwebproxy %@ %@ %@",
                                 qService, tb_shell_quote(server), port]];
            [commands addObject:[NSString stringWithFormat:@"/usr/sbin/networksetup -setwebproxystate %@ on", qService]];
        } else {
            [commands addObject:[NSString stringWithFormat:@"/usr/sbin/networksetup -setwebproxystate %@ off", qService]];
        }

        if ([saved[@"secureEnabled"] boolValue]) {
            NSString *server = saved[@"secureServer"] ?: @"";
            NSString *port = saved[@"securePort"] ?: @"0";
            [commands addObject:[NSString stringWithFormat:@"/usr/sbin/networksetup -setsecurewebproxy %@ %@ %@",
                                 qService, tb_shell_quote(server), port]];
            [commands addObject:[NSString stringWithFormat:@"/usr/sbin/networksetup -setsecurewebproxystate %@ on", qService]];
        } else {
            [commands addObject:[NSString stringWithFormat:@"/usr/sbin/networksetup -setsecurewebproxystate %@ off", qService]];
        }

        return tb_run_proxy_command([commands componentsJoinedByString:@" && "], err);
    }
}

int tb_cert_installed(const unsigned char *der, size_t len) {
    @autoreleasepool {
        if (!der || len == 0) {
            return 0;
        }
        NSData *target = [NSData dataWithBytes:der length:len];
        SecTrustSettingsDomain domains[] = {kSecTrustSettingsDomainUser, kSecTrustSettingsDomainAdmin};
        for (int d = 0; d < 2; d++) {
            CFArrayRef certs = NULL;
            OSStatus status = SecTrustSettingsCopyCertificates(domains[d], &certs);
            if (status != errSecSuccess || !certs) {
                continue;
            }
            CFIndex count = CFArrayGetCount(certs);
            for (CFIndex i = 0; i < count; i++) {
                SecCertificateRef cert = (SecCertificateRef)CFArrayGetValueAtIndex(certs, i);
                CFDataRef data = SecCertificateCopyData(cert);
                if (data) {
                    BOOL match = [(__bridge NSData *)data isEqualToData:target];
                    CFRelease(data);
                    if (match) {
                        CFRelease(certs);
                        return 1;
                    }
                }
            }
            CFRelease(certs);
        }
        return 0;
    }
}

@interface CardView : NSView
@end

@implementation CardView
- (instancetype)initWithFrame:(NSRect)frame {
    self = [super initWithFrame:frame];
    if (self) {
        self.wantsLayer = YES;
        self.layer.cornerRadius = 12;
        self.layer.borderWidth = 1;
    }
    return self;
}
- (BOOL)wantsUpdateLayer {
    return YES;
}
- (void)updateLayer {
    self.layer.backgroundColor = [NSColor.controlBackgroundColor CGColor];
    self.layer.borderColor = [NSColor.separatorColor CGColor];
    self.layer.cornerRadius = 12;
    self.layer.borderWidth = 1;
}
- (void)viewDidChangeEffectiveAppearance {
    [super viewDidChangeEffectiveAppearance];
    self.needsDisplay = YES;
}
@end

static NSTextField *TBLabel(NSString *text, CGFloat size, NSFontWeight weight, NSColor *color, BOOL wraps) {
    NSTextField *label = [NSTextField labelWithString:text ?: @""];
    label.font = [NSFont systemFontOfSize:size weight:weight];
    label.textColor = color ?: NSColor.labelColor;
    label.translatesAutoresizingMaskIntoConstraints = NO;
    if (wraps) {
        label.lineBreakMode = NSLineBreakByWordWrapping;
        label.maximumNumberOfLines = 0;
    } else {
        label.lineBreakMode = NSLineBreakByTruncatingTail;
        label.maximumNumberOfLines = 1;
    }
    return label;
}

static NSStackView *TBStack(NSArray<NSView *> *views, CGFloat spacing) {
    NSStackView *stack = [[NSStackView alloc] initWithFrame:NSZeroRect];
    stack.orientation = NSUserInterfaceLayoutOrientationVertical;
    stack.alignment = NSLayoutAttributeLeading;
    stack.spacing = spacing;
    stack.translatesAutoresizingMaskIntoConstraints = NO;
    for (NSView *v in views) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [stack addArrangedSubview:v];
    }
    return stack;
}

static NSStackView *TBRow(NSArray<NSView *> *views, CGFloat spacing) {
    NSStackView *row = [[NSStackView alloc] initWithFrame:NSZeroRect];
    row.orientation = NSUserInterfaceLayoutOrientationHorizontal;
    row.alignment = NSLayoutAttributeCenterY;
    row.spacing = spacing;
    row.translatesAutoresizingMaskIntoConstraints = NO;
    for (NSView *v in views) {
        v.translatesAutoresizingMaskIntoConstraints = NO;
        [row addArrangedSubview:v];
    }
    return row;
}

static NSView *TBSpacer(void) {
    NSView *spacer = [[NSView alloc] initWithFrame:NSZeroRect];
    spacer.translatesAutoresizingMaskIntoConstraints = NO;
    [spacer setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [spacer setContentCompressionResistancePriority:1 forOrientation:NSLayoutConstraintOrientationHorizontal];
    [spacer.widthAnchor constraintGreaterThanOrEqualToConstant:8].active = YES;
    return spacer;
}

static CardView *TBCard(NSStackView *content) {
    CardView *card = [[CardView alloc] initWithFrame:NSZeroRect];
    card.translatesAutoresizingMaskIntoConstraints = NO;
    NSStackView *inner = content;
    inner.edgeInsets = NSEdgeInsetsMake(14, 16, 14, 16);
    inner.translatesAutoresizingMaskIntoConstraints = NO;
    [card addSubview:inner];
    [NSLayoutConstraint activateConstraints:@[
        [inner.leadingAnchor constraintEqualToAnchor:card.leadingAnchor],
        [inner.trailingAnchor constraintEqualToAnchor:card.trailingAnchor],
        [inner.topAnchor constraintEqualToAnchor:card.topAnchor],
        [inner.bottomAnchor constraintEqualToAnchor:card.bottomAnchor],
    ]];
    return card;
}

static void TBFillWidth(NSView *view, NSStackView *stack) {
    [view.widthAnchor constraintEqualToAnchor:stack.widthAnchor constant:-32].active = YES;
}

@interface TuiBraveController : NSObject <NSApplicationDelegate, NSTextFieldDelegate>
@property(strong) NSWindow *window;
@property(strong) NSTextField *orderField;
@property(strong) NSTextField *statusLabel;
@property(strong) NSTextField *proxyDetailLabel;
@property(strong) NSTextField *certNameLabel;
@property(strong) NSTextField *certStatusLabel;
@property(strong) NSTextField *fingerprintLabel;
@property(strong) NSTextField *versionLabel;
@property(strong) NSSwitch *proxySwitch;
@property(strong) NSButton *installButton;
@property(strong) NSButton *removeButton;
@property(strong) NSTextView *logView;
@property(strong) NSTimer *timer;
@property(strong) NSDictionary *lastState;
@property(strong) NSString *lastLogs;
@property(assign) BOOL orderDirty;
@end

@implementation TuiBraveController

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    [self buildMenu];
    [self buildWindow];
    [self refreshState];
    self.timer = [NSTimer timerWithTimeInterval:0.5 target:self selector:@selector(tick:) userInfo:nil repeats:YES];
    [[NSRunLoop mainRunLoop] addTimer:self.timer forMode:NSRunLoopCommonModes];
    [NSApp activateIgnoringOtherApps:YES];
}

- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender {
    return YES;
}

- (void)applicationWillTerminate:(NSNotification *)notification {
    [self.timer invalidate];
    [self callAction:"shutdown" arg:@""];
}

- (void)buildMenu {
    NSMenu *menubar = [[NSMenu alloc] initWithTitle:@"Main"];
    NSMenuItem *appItem = [[NSMenuItem alloc] initWithTitle:@"TuiBrave" action:nil keyEquivalent:@""];
    NSMenu *appMenu = [[NSMenu alloc] initWithTitle:@"TuiBrave"];
    [appMenu addItemWithTitle:@"About TuiBrave" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
    [appMenu addItem:[NSMenuItem separatorItem]];
    [appMenu addItemWithTitle:@"Quit TuiBrave" action:@selector(terminate:) keyEquivalent:@"q"];
    appItem.submenu = appMenu;
    [menubar addItem:appItem];

    NSMenuItem *editItem = [[NSMenuItem alloc] initWithTitle:@"Edit" action:nil keyEquivalent:@""];
    NSMenu *editMenu = [[NSMenu alloc] initWithTitle:@"Edit"];
    [editMenu addItemWithTitle:@"Cut" action:@selector(cut:) keyEquivalent:@"x"];
    [editMenu addItemWithTitle:@"Copy" action:@selector(copy:) keyEquivalent:@"c"];
    [editMenu addItemWithTitle:@"Paste" action:@selector(paste:) keyEquivalent:@"v"];
    [editMenu addItemWithTitle:@"Select All" action:@selector(selectAll:) keyEquivalent:@"a"];
    editItem.submenu = editMenu;
    [menubar addItem:editItem];

    NSApp.mainMenu = menubar;
}

- (void)buildWindow {
    NSRect frame = NSMakeRect(0, 0, 920, 780);
    NSWindow *window = [[NSWindow alloc] initWithContentRect:frame
                                                   styleMask:(NSWindowStyleMaskTitled |
                                                              NSWindowStyleMaskClosable |
                                                              NSWindowStyleMaskMiniaturizable |
                                                              NSWindowStyleMaskResizable)
                                                     backing:NSBackingStoreBuffered
                                                       defer:NO];
    window.title = @"TuiBrave";
    window.minSize = NSMakeSize(800, 660);
    window.releasedWhenClosed = NO;
    [window center];
    self.window = window;

    NSView *content = window.contentView;
    content.wantsLayer = YES;

    NSImage *logo = [[NSImage alloc] initWithContentsOfFile:[[NSBundle mainBundle] pathForResource:@"logo" ofType:@"png"]];
    NSImageView *logoView = [[NSImageView alloc] initWithFrame:NSZeroRect];
    logoView.translatesAutoresizingMaskIntoConstraints = NO;
    logoView.image = logo;
    logoView.imageScaling = NSImageScaleProportionallyUpOrDown;
    logoView.wantsLayer = YES;
    logoView.layer.cornerRadius = 10;
    logoView.layer.masksToBounds = YES;
    [logoView.widthAnchor constraintEqualToConstant:44].active = YES;
    [logoView.heightAnchor constraintEqualToConstant:44].active = YES;

    NSTextField *title = TBLabel(@"TuiBrave", 20, NSFontWeightSemibold, NSColor.labelColor, NO);
    NSTextField *subtitle = TBLabel(@"Brave Origin local proxy", 11, NSFontWeightRegular, NSColor.secondaryLabelColor, NO);
    NSStackView *titles = TBStack(@[title, subtitle], 1);
    self.versionLabel = TBLabel(@"Version dev", 11, NSFontWeightRegular, NSColor.tertiaryLabelColor, NO);
    NSStackView *header = TBRow(@[logoView, titles, TBSpacer(), self.versionLabel], 12);

    // Purchase ID card
    NSTextField *purchaseTitle = TBLabel(@"Purchase ID", 13, NSFontWeightSemibold, NSColor.labelColor, NO);
    NSTextField *purchaseHint = TBLabel(@"Served locally for Brave Origin requests", 11, NSFontWeightRegular, NSColor.secondaryLabelColor, NO);
    self.orderField = [[NSTextField alloc] initWithFrame:NSZeroRect];
    self.orderField.translatesAutoresizingMaskIntoConstraints = NO;
    self.orderField.placeholderString = @"TuiBrave-123";
    self.orderField.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
    self.orderField.bezelStyle = NSTextFieldRoundedBezel;
    self.orderField.delegate = self;
    self.orderField.target = self;
    self.orderField.action = @selector(orderFieldChanged:);
    NSTextField *orderHint = TBLabel(@"Letters, digits, . _ ~ -", 11, NSFontWeightRegular, NSColor.tertiaryLabelColor, NO);
    NSStackView *purchaseStack = TBStack(@[purchaseTitle, purchaseHint, self.orderField, orderHint], 8);
    TBFillWidth(self.orderField, purchaseStack);
    TBFillWidth(purchaseHint, purchaseStack);
    TBFillWidth(orderHint, purchaseStack);
    CardView *purchaseCard = TBCard(purchaseStack);

    // Proxy card
    NSTextField *proxyTitle = TBLabel(@"Proxy", 13, NSFontWeightSemibold, NSColor.labelColor, NO);
    self.statusLabel = TBLabel(@"Off", 12, NSFontWeightMedium, NSColor.secondaryLabelColor, NO);
    self.proxySwitch = [[NSSwitch alloc] initWithFrame:NSZeroRect];
    self.proxySwitch.translatesAutoresizingMaskIntoConstraints = NO;
    self.proxySwitch.target = self;
    self.proxySwitch.action = @selector(toggleProxy:);
    NSStackView *proxyTop = TBRow(@[proxyTitle, self.statusLabel, TBSpacer(), self.proxySwitch], 10);
    self.proxyDetailLabel = TBLabel(@"Turn on to route Brave through the local proxy.", 11, NSFontWeightRegular, NSColor.secondaryLabelColor, YES);
    NSStackView *proxyStack = TBStack(@[proxyTop, self.proxyDetailLabel], 8);
    TBFillWidth(proxyTop, proxyStack);
    TBFillWidth(self.proxyDetailLabel, proxyStack);
    CardView *proxyCard = TBCard(proxyStack);

    // Certificate card
    NSTextField *certTitle = TBLabel(@"Certificate", 13, NSFontWeightSemibold, NSColor.labelColor, NO);
    self.certNameLabel = TBLabel(@"TuiBrave", 13, NSFontWeightMedium, NSColor.labelColor, NO);
    self.certStatusLabel = TBLabel(@"Not trusted", 11, NSFontWeightRegular, NSColor.secondaryLabelColor, NO);
    self.fingerprintLabel = TBLabel(@"SHA-256  ", 10, NSFontWeightRegular, NSColor.secondaryLabelColor, YES);
    self.fingerprintLabel.font = [NSFont monospacedSystemFontOfSize:10 weight:NSFontWeightRegular];
    self.fingerprintLabel.selectable = YES;
    self.installButton = [NSButton buttonWithTitle:@"Install Certificate" target:self action:@selector(installCert:)];
    self.installButton.translatesAutoresizingMaskIntoConstraints = NO;
    self.installButton.bezelStyle = NSBezelStyleRounded;
    self.removeButton = [NSButton buttonWithTitle:@"Remove Certificate" target:self action:@selector(removeCert:)];
    self.removeButton.translatesAutoresizingMaskIntoConstraints = NO;
    self.removeButton.bezelStyle = NSBezelStyleRounded;
    NSStackView *certButtons = TBRow(@[self.installButton, self.removeButton], 10);
    NSStackView *certStack = TBStack(@[certTitle, self.certNameLabel, self.certStatusLabel, self.fingerprintLabel, certButtons], 6);
    TBFillWidth(self.certNameLabel, certStack);
    TBFillWidth(self.certStatusLabel, certStack);
    TBFillWidth(self.fingerprintLabel, certStack);
    TBFillWidth(certButtons, certStack);
    CardView *certCard = TBCard(certStack);

    // Log card
    NSTextField *logTitle = TBLabel(@"Activity", 13, NSFontWeightSemibold, NSColor.labelColor, NO);
    NSScrollView *scroll = [[NSScrollView alloc] initWithFrame:NSZeroRect];
    scroll.translatesAutoresizingMaskIntoConstraints = NO;
    scroll.hasVerticalScroller = YES;
    scroll.autohidesScrollers = YES;
    scroll.borderType = NSNoBorder;
    scroll.drawsBackground = NO;
    self.logView = [[NSTextView alloc] initWithFrame:NSMakeRect(0, 0, 600, 200)];
    self.logView.editable = NO;
    self.logView.selectable = YES;
    self.logView.drawsBackground = NO;
    self.logView.font = [NSFont monospacedSystemFontOfSize:11 weight:NSFontWeightRegular];
    self.logView.textColor = NSColor.secondaryLabelColor;
    self.logView.verticallyResizable = YES;
    self.logView.horizontallyResizable = NO;
    self.logView.autoresizingMask = NSViewWidthSizable;
    self.logView.minSize = NSMakeSize(0, 0);
    self.logView.maxSize = NSMakeSize(FLT_MAX, FLT_MAX);
    self.logView.textContainer.widthTracksTextView = YES;
    self.logView.textContainer.containerSize = NSMakeSize(FLT_MAX, FLT_MAX);
    scroll.documentView = self.logView;
    [scroll.heightAnchor constraintGreaterThanOrEqualToConstant:150].active = YES;
    [scroll setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationVertical];
    NSStackView *logStack = TBStack(@[logTitle, scroll], 8);
    TBFillWidth(scroll, logStack);
    CardView *logCard = TBCard(logStack);
    [logCard setContentHuggingPriority:1 forOrientation:NSLayoutConstraintOrientationVertical];
    [logCard.heightAnchor constraintGreaterThanOrEqualToConstant:200].active = YES;

    NSStackView *root = [[NSStackView alloc] initWithFrame:NSZeroRect];
    root.orientation = NSUserInterfaceLayoutOrientationVertical;
    root.alignment = NSLayoutAttributeLeading;
    root.spacing = 12;
    root.distribution = NSStackViewDistributionFill;
    root.translatesAutoresizingMaskIntoConstraints = NO;
    for (NSView *view in @[header, purchaseCard, proxyCard, certCard, logCard]) {
        view.translatesAutoresizingMaskIntoConstraints = NO;
        [root addArrangedSubview:view];
        [view.widthAnchor constraintEqualToAnchor:root.widthAnchor].active = YES;
    }
    [content addSubview:root];
    [NSLayoutConstraint activateConstraints:@[
        [root.leadingAnchor constraintEqualToAnchor:content.leadingAnchor constant:22],
        [root.trailingAnchor constraintEqualToAnchor:content.trailingAnchor constant:-22],
        [root.topAnchor constraintEqualToAnchor:content.topAnchor constant:16],
        [root.bottomAnchor constraintEqualToAnchor:content.bottomAnchor constant:-18],
    ]];

    [window makeKeyAndOrderFront:nil];
}

- (NSDictionary *)parseJSONResponse:(char *)raw {
    if (!raw) {
        return nil;
    }
    NSString *str = [NSString stringWithUTF8String:raw];
    GoFree(raw);
    if (!str) {
        return nil;
    }
    NSData *data = [str dataUsingEncoding:NSUTF8StringEncoding];
    id obj = [NSJSONSerialization JSONObjectWithData:data options:0 error:nil];
    return [obj isKindOfClass:[NSDictionary class]] ? obj : nil;
}

- (void)refreshState {
    NSDictionary *state = [self parseJSONResponse:GoStateJSON()];
    if (state) {
        [self applyState:state];
    }
}

- (void)tick:(NSTimer *)timer {
    [self refreshState];
}

- (void)showAlert:(NSString *)message {
    NSAlert *alert = [[NSAlert alloc] init];
    alert.messageText = @"TuiBrave";
    alert.informativeText = message;
    [alert addButtonWithTitle:@"OK"];
    if (self.window && self.window.visible) {
        [alert beginSheetModalForWindow:self.window completionHandler:nil];
    } else {
        [alert runModal];
    }
}

- (NSDictionary *)callAction:(const char *)action arg:(NSString *)arg {
    char *raw = GoAction((char *)action, (char *)(arg ? arg.UTF8String : ""));
    NSDictionary *state = [self parseJSONResponse:raw];
    if (state) {
        [self applyState:state];
        id alert = state[@"alert"];
        if ([alert isKindOfClass:[NSString class]] && [alert length] > 0) {
            [self showAlert:alert];
        }
    }
    return state;
}

- (void)applyState:(NSDictionary *)state {
    self.lastState = state;
    NSInteger kind = [state[@"kind"] integerValue];

    NSString *orderID = state[@"orderId"] ?: @"";
    if (!self.orderDirty && ![orderID isEqualToString:self.orderField.stringValue]) {
        self.orderField.stringValue = orderID;
    }
    self.orderField.enabled = (kind != 1 && kind != 2);

    NSString *status = state[@"status"] ?: @"Off";
    self.statusLabel.stringValue = status;
    if (kind == 2) {
        self.statusLabel.textColor = NSColor.systemGreenColor;
    } else if (kind == 3) {
        self.statusLabel.textColor = NSColor.systemRedColor;
    } else if (kind == 1) {
        self.statusLabel.textColor = NSColor.systemOrangeColor;
    } else {
        self.statusLabel.textColor = NSColor.secondaryLabelColor;
    }
    self.proxySwitch.state = (kind == 1 || kind == 2) ? NSControlStateValueOn : NSControlStateValueOff;
    self.proxySwitch.enabled = (kind != 1);

    NSString *http = state[@"httpAddr"] ?: @"";
    NSString *socks = state[@"socksAddr"] ?: @"";
    if ([http length] > 0) {
        self.proxyDetailLabel.stringValue = [NSString stringWithFormat:@"HTTP  %@   ·   SOCKS5  %@", http, socks];
    } else {
        self.proxyDetailLabel.stringValue = @"Turn on to route Brave through the local proxy.";
    }

    NSString *certName = state[@"certName"] ?: @"TuiBrave";
    NSString *expiry = state[@"certExpiry"] ?: @"";
    if ([expiry length] > 0) {
        self.certNameLabel.stringValue = [NSString stringWithFormat:@"%@ · expires %@", certName, expiry];
    } else {
        self.certNameLabel.stringValue = certName;
    }
    BOOL installed = [state[@"certInstalled"] boolValue];
    self.certStatusLabel.stringValue = installed ? @"Trusted for the current user" : @"Not trusted";
    self.certStatusLabel.textColor = installed ? NSColor.systemGreenColor : NSColor.secondaryLabelColor;
    self.fingerprintLabel.stringValue = [NSString stringWithFormat:@"SHA-256  %@", state[@"certFingerprint"] ?: @""];
    self.installButton.enabled = !installed;
    self.removeButton.enabled = installed;

    NSString *version = state[@"version"] ?: @"dev";
    self.versionLabel.stringValue = [NSString stringWithFormat:@"Version %@", version];

    NSString *logs = state[@"logs"] ?: @"";
    if (![logs isEqualToString:self.lastLogs]) {
        self.lastLogs = logs;
        self.logView.string = logs;
        if (self.logView.string.length > 0) {
            [self.logView scrollRangeToVisible:NSMakeRange(self.logView.string.length, 0)];
        }
    }
}

- (void)commitOrderID {
    self.orderDirty = NO;
    [self callAction:"setOrderID" arg:self.orderField.stringValue];
}

- (void)orderFieldChanged:(id)sender {
    [self commitOrderID];
}

- (void)controlTextDidChange:(NSNotification *)notification {
    if (notification.object == self.orderField) {
        self.orderDirty = YES;
    }
}

- (void)controlTextDidEndEditing:(NSNotification *)notification {
    if (notification.object == self.orderField) {
        [self commitOrderID];
    }
}

- (void)toggleProxy:(id)sender {
    if (self.orderDirty) {
        [self commitOrderID];
    }
    NSInteger kind = [self.lastState[@"kind"] integerValue];
    if (kind == 2) {
        [self callAction:"stop" arg:@""];
    } else if (kind != 1) {
        [self callAction:"setOrderID" arg:self.orderField.stringValue];
        [self callAction:"start" arg:@""];
    }
}

- (void)installCert:(id)sender {
    [self callAction:"installCert" arg:@""];
}

- (void)removeCert:(id)sender {
    [self callAction:"removeCert" arg:@""];
}

@end

static TuiBraveController *tbController = nil;

int tb_run_app(void) {
    @autoreleasepool {
        NSApplication *app = [NSApplication sharedApplication];
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        tbController = [[TuiBraveController alloc] init];
        app.delegate = tbController;
        [app run];
    }
    return 0;
}
