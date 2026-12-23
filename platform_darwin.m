//go:build darwin && cgo

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <IOKit/IOKitLib.h>
#import <IOKit/serial/IOSerialKeys.h>
#include "platform_darwin.h"
#include <stdlib.h>
#include <string.h>

// Walk the device's ancestors: serial services do not themselves carry USB IDs.
static NSInteger usbProperty(io_registry_entry_t entry, CFStringRef key) {
    CFTypeRef value = IORegistryEntrySearchCFProperty(entry, kIOServicePlane, key,
        kCFAllocatorDefault, kIORegistryIterateRecursively | kIORegistryIterateParents);
    NSInteger number = -1;
    if (value && CFGetTypeID(value) == CFNumberGetTypeID())
        number = [(__bridge NSNumber *)value integerValue];
    if (value) CFRelease(value);
    return number;
}

char *dipdesk_ports(void) {
    @autoreleasepool {
        NSMutableArray *ports = [NSMutableArray array];
        io_iterator_t iterator = 0;
        CFMutableDictionaryRef match = IOServiceMatching(kIOSerialBSDServiceValue);
        if (!match) return strdup("[]");
        CFDictionarySetValue(match, CFSTR(kIOSerialBSDTypeKey), CFSTR(kIOSerialBSDAllTypes));
        if (IOServiceGetMatchingServices(kIOMainPortDefault, match, &iterator) == KERN_SUCCESS) {
            io_object_t service;
            while ((service = IOIteratorNext(iterator))) {
                CFTypeRef path = IORegistryEntryCreateCFProperty(service, CFSTR(kIOCalloutDeviceKey), kCFAllocatorDefault, 0);
                if (path && CFGetTypeID(path) == CFStringGetTypeID()) {
                    NSString *name = (__bridge NSString *)path;
                    NSInteger vendor = usbProperty(service, CFSTR("idVendor"));
                    NSInteger product = usbProperty(service, CFSTR("idProduct"));
                    // Ignore Bluetooth and built-in debug ports; retain USB serial adapters.
                    if (vendor >= 0 && [name hasPrefix:@"/dev/cu."])
                        [ports addObject:@{@"name": name, @"h4": @((vendor == 0x0483 && product == 0x5740) || (vendor == 0x04b4 && product == 0x0008))}];
                }
                if (path) CFRelease(path);
                IOObjectRelease(service);
            }
            IOObjectRelease(iterator);
        }
        [ports sortUsingComparator:^NSComparisonResult(NSDictionary *a, NSDictionary *b) {
            if ([a[@"h4"] boolValue] != [b[@"h4"] boolValue]) return [a[@"h4"] boolValue] ? NSOrderedAscending : NSOrderedDescending;
            return [a[@"name"] localizedStandardCompare:b[@"name"]];
        }];
        NSData *json = [NSJSONSerialization dataWithJSONObject:ports options:0 error:nil];
        return json ? strndup(json.bytes, json.length) : strdup("[]");
    }
}

@interface DipDeskDelegate : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate>
@property(strong) NSWindow *window;
@property(strong) WKWebView *web;
@property(strong) NSURL *baseURL;
@end

@implementation DipDeskDelegate
- (void)finish {
    // Return to Go so disconnect() restores the device's settings before exit.
    [NSApp stop:nil];
    NSEvent *event = [NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint
        modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0];
    [NSApp postEvent:event atStart:YES];
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    [self finish]; return NSTerminateCancel;
}
- (void)windowWillClose:(NSNotification *)notification { [self finish]; }
- (BOOL)applicationShouldHandleReopen:(NSApplication *)sender hasVisibleWindows:(BOOL)visible {
    [self.window makeKeyAndOrderFront:nil]; return YES;
}
- (BOOL)isLocal:(NSURL *)url {
    return [url.scheme isEqualToString:self.baseURL.scheme] &&
        [url.host isEqualToString:self.baseURL.host] && [url.port isEqualToNumber:self.baseURL.port];
}
- (void)webView:(WKWebView *)webView decidePolicyForNavigationAction:(WKNavigationAction *)action
    decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    if ([self isLocal:action.request.URL]) { decisionHandler(WKNavigationActionPolicyAllow); return; }
    NSURL *url = action.request.URL;
    if ([url.scheme isEqualToString:@"https"] || [url.scheme isEqualToString:@"http"])
        [[NSWorkspace sharedWorkspace] openURL:url];
    decisionHandler(WKNavigationActionPolicyCancel);
}
- (WKWebView *)webView:(WKWebView *)webView createWebViewWithConfiguration:(WKWebViewConfiguration *)config
    forNavigationAction:(WKNavigationAction *)action windowFeatures:(WKWindowFeatures *)features {
    if ([self isLocal:action.request.URL]) [webView loadRequest:action.request];
    return nil;
}
- (void)webView:(WKWebView *)webView runJavaScriptAlertPanelWithMessage:(NSString *)message
    initiatedByFrame:(WKFrameInfo *)frame completionHandler:(void (^)(void))completion {
    NSAlert *alert = [[NSAlert alloc] init]; alert.messageText = @"DipDesk";
    alert.informativeText = message; [alert runModal]; completion();
}
- (void)zoomIn:(id)sender { self.web.pageZoom = MIN(3.0, self.web.pageZoom + 0.1); }
- (void)zoomOut:(id)sender { self.web.pageZoom = MAX(0.5, self.web.pageZoom - 0.1); }
- (void)zoomReset:(id)sender { self.web.pageZoom = 1.0; }
@end

static void addMenu(NSMenu *bar, NSString *title, NSArray<NSArray *> *items, id target) {
    NSMenuItem *top = [[NSMenuItem alloc] init];
    NSMenu *menu = [[NSMenu alloc] initWithTitle:title];
    top.submenu = menu; [bar addItem:top];
    for (NSArray *item in items) {
        NSMenuItem *entry = [[NSMenuItem alloc] initWithTitle:item[0]
            action:NSSelectorFromString(item[1]) keyEquivalent:item[2]];
        if (target) entry.target = target;
        [menu addItem:entry];
    }
}

void dipdesk_window(const char *url) {
    @autoreleasepool {
        NSApplication *app = [NSApplication sharedApplication];
        [app setActivationPolicy:NSApplicationActivationPolicyRegular];
        DipDeskDelegate *delegate = [[DipDeskDelegate alloc] init];
        delegate.baseURL = [NSURL URLWithString:[NSString stringWithUTF8String:url]];
        app.delegate = delegate;
        NSMenu *bar = [[NSMenu alloc] init];
        addMenu(bar, @"DipDesk", @[@[@"About DipDesk", @"orderFrontStandardAboutPanel:", @""],
            @[@"Hide DipDesk", @"hide:", @"h"], @[@"Quit DipDesk", @"terminate:", @"q"]], nil);
        addMenu(bar, @"Edit", @[@[@"Undo", @"undo:", @"z"], @[@"Cut", @"cut:", @"x"],
            @[@"Copy", @"copy:", @"c"], @[@"Paste", @"paste:", @"v"], @[@"Select All", @"selectAll:", @"a"]], nil);
        addMenu(bar, @"View", @[@[@"Zoom In", @"zoomIn:", @"+"], @[@"Zoom Out", @"zoomOut:", @"-"],
            @[@"Actual Size", @"zoomReset:", @"0"]], delegate);
        addMenu(bar, @"Window", @[@[@"Minimize", @"performMiniaturize:", @"m"], @[@"Close", @"performClose:", @"w"]], nil);
        app.mainMenu = bar;
        NSWindow *window = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1360, 860)
            styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable
            backing:NSBackingStoreBuffered defer:NO];
        window.title = @"DipDesk"; window.minSize = NSMakeSize(1080, 700);
        window.releasedWhenClosed = NO; window.delegate = delegate;
        [window setFrameAutosaveName:@"DipDeskMainWindow"];
        if (![window setFrameUsingName:@"DipDeskMainWindow"]) [window center];
        WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
        WKWebView *web = [[WKWebView alloc] initWithFrame:window.contentView.bounds configuration:config];
        web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
        web.navigationDelegate = delegate; web.UIDelegate = delegate;
        delegate.window = window; delegate.web = web;
        window.contentView = web;
        [web loadRequest:[NSURLRequest requestWithURL:delegate.baseURL]];
        [window makeKeyAndOrderFront:nil]; [app activateIgnoringOtherApps:YES];
        [app run];
        web.navigationDelegate = nil; web.UIDelegate = nil;
        [web stopLoading]; [window orderOut:nil]; app.delegate = nil;
        delegate.web = nil; delegate.window = nil;
    }
}
void dipdesk_error(const char *message) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        NSAlert *alert = [[NSAlert alloc] init]; alert.messageText = @"DipDesk";
        alert.informativeText = [NSString stringWithUTF8String:message];
        [alert runModal];
    }
}
int dipdesk_activate(int pid) {
    @autoreleasepool {
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        return app && [app activateWithOptions:NSApplicationActivateIgnoringOtherApps];
    }
}
