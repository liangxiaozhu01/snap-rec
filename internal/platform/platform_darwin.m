#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>
#include "platform_darwin.h"

extern void goSnapRecDarwinAction(int actionId);
extern int goSnapRecDarwinIsZH(void);

enum {
	SR_ACT_SCREENSHOT = 1,
	SR_ACT_RECORD     = 2,
	SR_ACT_SETTINGS   = 3,
	SR_ACT_HOME       = 4,
	SR_ACT_QUIT       = 5
};

@interface SnapRecBorderView : NSView
@end

@implementation SnapRecBorderView
- (void)drawRect:(NSRect)dirtyRect {
	[[NSColor clearColor] setFill];
	NSRectFill(self.bounds);

	NSColor *red = [NSColor colorWithSRGBRed:(239.0/255.0) green:(68.0/255.0) blue:(68.0/255.0) alpha:1.0];
	[red setStroke];
	NSBezierPath *path = [NSBezierPath bezierPathWithRect:NSInsetRect(self.bounds, 1.5, 1.5)];
	[path setLineWidth:3.0];
	[path stroke];
}
@end

@interface SnapRecTrayController : NSObject <NSMenuDelegate>
@property (strong) NSStatusItem *statusItem;
@property (strong) NSMenu *menu;
@property (strong) NSMenuItem *itemShot;
@property (strong) NSMenuItem *itemRec;
@property (strong) NSMenuItem *itemSettings;
@property (strong) NSMenuItem *itemHome;
@property (strong) NSMenuItem *itemQuit;
@end

@implementation SnapRecTrayController
- (void)menuNeedsUpdate:(NSMenu *)menu {
	int zh = goSnapRecDarwinIsZH();
	self.itemShot.title     = zh ? @"区域截屏" : @"Region Screenshot";
	self.itemRec.title      = zh ? @"区域录屏" : @"Region Record";
	self.itemSettings.title = zh ? @"设置"     : @"Settings";
	self.itemHome.title     = zh ? @"打开主界面" : @"Open Main Window";
	self.itemQuit.title     = zh ? @"退出"     : @"Quit";
}

- (void)onShot:(id)sender     { goSnapRecDarwinAction(SR_ACT_SCREENSHOT); }
- (void)onRec:(id)sender      { goSnapRecDarwinAction(SR_ACT_RECORD); }
- (void)onSettings:(id)sender { goSnapRecDarwinAction(SR_ACT_SETTINGS); }
- (void)onHome:(id)sender     { goSnapRecDarwinAction(SR_ACT_HOME); }
- (void)onQuit:(id)sender     { goSnapRecDarwinAction(SR_ACT_QUIT); }
@end

static SnapRecTrayController *gTrayCtrl = nil;
static NSWindow *gBorderWin = nil;
static EventHotKeyRef gHotKeyShot = NULL;
static EventHotKeyRef gHotKeyRec = NULL;
static EventHandlerRef gHotKeyHandler = NULL;

static OSStatus snapRecHotKeyCallback(EventHandlerCallRef nextHandler, EventRef theEvent, void *userData) {
	EventHotKeyID hkID;
	if (GetEventParameter(theEvent, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof(hkID), NULL, &hkID) == noErr) {
		if (hkID.id == 1) {
			goSnapRecDarwinAction(SR_ACT_SCREENSHOT);
		} else if (hkID.id == 2) {
			goSnapRecDarwinAction(SR_ACT_RECORD);
		}
	}
	return noErr;
}

void srInitTrayAndHotkeys(const void *iconBytes, int iconLen) {
	NSData *iconData = nil;
	if (iconBytes != NULL && iconLen > 0) {
		iconData = [NSData dataWithBytes:iconBytes length:iconLen];
	}
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gTrayCtrl == nil) {
			gTrayCtrl = [[SnapRecTrayController alloc] init];
			gTrayCtrl.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSSquareStatusItemLength];
			if (iconData != nil) {
				NSImage *img = [[NSImage alloc] initWithData:iconData];
				[img setSize:NSMakeSize(18, 18)];
				gTrayCtrl.statusItem.button.image = img;
			} else {
				gTrayCtrl.statusItem.button.title = @"SR";
			}

			NSMenu *menu = [[NSMenu alloc] init];
			menu.delegate = gTrayCtrl;

			gTrayCtrl.itemShot = [[NSMenuItem alloc] initWithTitle:@"Region Screenshot" action:@selector(onShot:) keyEquivalent:@""];
			gTrayCtrl.itemShot.target = gTrayCtrl;
			gTrayCtrl.itemRec = [[NSMenuItem alloc] initWithTitle:@"Region Record" action:@selector(onRec:) keyEquivalent:@""];
			gTrayCtrl.itemRec.target = gTrayCtrl;
			gTrayCtrl.itemSettings = [[NSMenuItem alloc] initWithTitle:@"Settings" action:@selector(onSettings:) keyEquivalent:@""];
			gTrayCtrl.itemSettings.target = gTrayCtrl;
			gTrayCtrl.itemHome = [[NSMenuItem alloc] initWithTitle:@"Open Main Window" action:@selector(onHome:) keyEquivalent:@""];
			gTrayCtrl.itemHome.target = gTrayCtrl;
			gTrayCtrl.itemQuit = [[NSMenuItem alloc] initWithTitle:@"Quit" action:@selector(onQuit:) keyEquivalent:@""];
			gTrayCtrl.itemQuit.target = gTrayCtrl;

			[menu addItem:gTrayCtrl.itemShot];
			[menu addItem:gTrayCtrl.itemRec];
			[menu addItem:gTrayCtrl.itemSettings];
			[menu addItem:gTrayCtrl.itemHome];
			[menu addItem:[NSMenuItem separatorItem]];
			[menu addItem:gTrayCtrl.itemQuit];

			gTrayCtrl.menu = menu;
			gTrayCtrl.statusItem.menu = menu;
		}

		if (gHotKeyHandler == NULL) {
			EventTypeSpec eventType;
			eventType.eventClass = kEventClassKeyboard;
			eventType.eventKind = kEventHotKeyPressed;
			InstallApplicationEventHandler(&snapRecHotKeyCallback, 1, &eventType, NULL, &gHotKeyHandler);
		}
	});
}

void srUpdateHotkeys(unsigned int shotMods, unsigned int shotCode, int shotOk,
                     unsigned int recMods, unsigned int recCode, int recOk) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gHotKeyShot != NULL) {
			UnregisterEventHotKey(gHotKeyShot);
			gHotKeyShot = NULL;
		}
		if (gHotKeyRec != NULL) {
			UnregisterEventHotKey(gHotKeyRec);
			gHotKeyRec = NULL;
		}
		if (shotOk) {
			EventHotKeyID hkID = { 'SNPR', 1 };
			RegisterEventHotKey(shotCode, shotMods, hkID, GetApplicationEventTarget(), 0, &gHotKeyShot);
		}
		if (recOk) {
			EventHotKeyID hkID = { 'SNPR', 2 };
			RegisterEventHotKey(recCode, recMods, hkID, GetApplicationEventTarget(), 0, &gHotKeyRec);
		}
	});
}

void srShowRecordBorder(int x, int y, int w, int h) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSScreen *primary = [[NSScreen screens] firstObject];
		if (primary == nil) return;
		CGFloat screenH = primary.frame.size.height;
		CGFloat pad = 3.0;
		NSRect frame = NSMakeRect(x - pad, screenH - (y + h) - pad, w + pad * 2.0, h + pad * 2.0);

		if (gBorderWin == nil) {
			gBorderWin = [[NSWindow alloc] initWithContentRect:frame
			                                         styleMask:NSWindowStyleMaskBorderless
			                                           backing:NSBackingStoreBuffered
			                                             defer:NO];
			[gBorderWin setOpaque:NO];
			[gBorderWin setBackgroundColor:[NSColor clearColor]];
			[gBorderWin setHasShadow:NO];
			[gBorderWin setIgnoresMouseEvents:YES];
			[gBorderWin setLevel:NSFloatingWindowLevel];
			[gBorderWin setCollectionBehavior:NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorFullScreenAuxiliary];
			gBorderWin.contentView = [[SnapRecBorderView alloc] initWithFrame:NSMakeRect(0, 0, frame.size.width, frame.size.height)];
		} else {
			[gBorderWin setFrame:frame display:YES];
			[gBorderWin.contentView setFrame:NSMakeRect(0, 0, frame.size.width, frame.size.height)];
			[gBorderWin.contentView setNeedsDisplay:YES];
		}
		[gBorderWin orderFrontRegardless];
	});
}

void srHideRecordBorder(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gBorderWin != nil) {
			[gBorderWin orderOut:nil];
		}
	});
}

void srSetOverlayWindowMode(int frameless, int excludeCapture) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *win = [[NSApplication sharedApplication] mainWindow];
		if (win == nil) {
			for (NSWindow *w in [[NSApplication sharedApplication] windows]) {
				if (w != gBorderWin && [w isVisible]) {
					win = w;
					break;
				}
			}
		}
		if (win == nil) return;
		if (frameless) {
			[win setStyleMask:NSWindowStyleMaskBorderless];
		} else {
			[win setStyleMask:(NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable)];
		}
		[win setSharingType:(excludeCapture ? NSWindowSharingNone : NSWindowSharingReadOnly)];
	});
}

void srSetOverlayWindowBounds(int x, int y, int w, int h) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSScreen *primary = [[NSScreen screens] firstObject];
		if (primary == nil) return;
		NSWindow *win = [[NSApplication sharedApplication] mainWindow];
		if (win == nil) {
			for (NSWindow *item in [[NSApplication sharedApplication] windows]) {
				if (item != gBorderWin && [item isVisible]) {
					win = item;
					break;
				}
			}
		}
		if (win == nil) return;
		CGFloat screenH = primary.frame.size.height;
		NSRect frame = NSMakeRect(x, screenH - (y + h), w, h);
		[win setFrame:frame display:YES];
	});
}

void srForceForeground(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[[NSApplication sharedApplication] activateIgnoringOtherApps:YES];
		NSWindow *win = [[NSApplication sharedApplication] mainWindow];
		if (win != nil) {
			[win makeKeyAndOrderFront:nil];
		}
	});
}

void srStopAll(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gHotKeyShot != NULL) { UnregisterEventHotKey(gHotKeyShot); gHotKeyShot = NULL; }
		if (gHotKeyRec != NULL)  { UnregisterEventHotKey(gHotKeyRec);  gHotKeyRec = NULL; }
		if (gBorderWin != nil)   { [gBorderWin orderOut:nil]; gBorderWin = nil; }
		if (gTrayCtrl != nil && gTrayCtrl.statusItem != nil) {
			[[NSStatusBar systemStatusBar] removeStatusItem:gTrayCtrl.statusItem];
			gTrayCtrl = nil;
		}
	});
}

int srCopyPNGClipboard(const void *bytes, int len) {
	if (bytes == NULL || len <= 0) return 0;
	NSData *data = [NSData dataWithBytes:bytes length:len];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		[pb clearContents];
		[pb setData:data forType:NSPasteboardTypePNG];
	});
	return 1;
}

int srGetCursorPos(int *outX, int *outY) {
	CGEventRef ev = CGEventCreate(NULL);
	if (ev == NULL) return 0;
	CGPoint pt = CGEventGetLocation(ev);
	CFRelease(ev);
	*outX = (int)pt.x;
	*outY = (int)pt.y;
	return 1;
}

int srGetVisibleWindows(SRWinRect *outBuf, int maxCount, int selfPid) {
	CFArrayRef list = CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID);
	if (list == NULL) return 0;
	CFIndex count = CFArrayGetCount(list);
	int n = 0;
	for (CFIndex i = 0; i < count && n < maxCount; i++) {
		NSDictionary *info = (__bridge NSDictionary *)CFArrayGetValueAtIndex(list, i);
		NSNumber *layer = info[(NSString *)kCGWindowLayer];
		if (layer == nil || [layer intValue] != 0) continue;
		NSNumber *pid = info[(NSString *)kCGWindowOwnerPID];
		if (pid != nil && [pid intValue] == selfPid) continue;
		NSDictionary *boundsDict = info[(NSString *)kCGWindowBounds];
		if (boundsDict == nil) continue;
		CGRect b;
		if (!CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)boundsDict, &b)) continue;
		if (b.size.width < 48 || b.size.height < 48) continue;
		outBuf[n].x = (int)b.origin.x;
		outBuf[n].y = (int)b.origin.y;
		outBuf[n].w = (int)b.size.width;
		outBuf[n].h = (int)b.size.height;
		n++;
	}
	CFRelease(list);
	return n;
}

unsigned int srCarbonCtrlMask(void)   { return controlKey; }
unsigned int srCarbonShiftMask(void)  { return shiftKey; }
unsigned int srCarbonOptionMask(void) { return optionKey; }
unsigned int srCarbonCmdMask(void)    { return cmdKey; }
