//go:build darwin

package platform

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework Carbon

#import <Cocoa/Cocoa.h>
#import <Carbon/Carbon.h>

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

static void srInitTrayAndHotkeys(const void *iconBytes, int iconLen) {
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

static void srUpdateHotkeys(unsigned int shotMods, unsigned int shotCode, int shotOk,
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

static void srShowRecordBorder(int x, int y, int w, int h) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSScreen *primary = [[NSScreen screens] firstObject];
		if (primary == nil) return;
		CGFloat screenH = primary.frame.size.height;
		CGFloat pad = 3.0;
		// Convert top-left screen coordinates to Cocoa bottom-left coordinates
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

static void srHideRecordBorder(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gBorderWin != nil) {
			[gBorderWin orderOut:nil];
		}
	});
}

static void srSetOverlayWindowMode(int frameless, int excludeCapture) {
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

static void srSetOverlayWindowBounds(int x, int y, int w, int h) {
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

static void srForceForeground(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[[NSApplication sharedApplication] activateIgnoringOtherApps:YES];
		NSWindow *win = [[NSApplication sharedApplication] mainWindow];
		if (win != nil) {
			[win makeKeyAndOrderFront:nil];
		}
	});
}

static void srStopAll(void) {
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

static int srCopyPNGClipboard(const void *bytes, int len) {
	if (bytes == NULL || len <= 0) return 0;
	NSData *data = [NSData dataWithBytes:bytes length:len];
	dispatch_async(dispatch_get_main_queue(), ^{
		NSPasteboard *pb = [NSPasteboard generalPasteboard];
		[pb clearContents];
		[pb setData:data forType:NSPasteboardTypePNG];
	});
	return 1;
}

static int srGetCursorPos(int *outX, int *outY) {
	CGEventRef ev = CGEventCreate(NULL);
	if (ev == NULL) return 0;
	CGPoint pt = CGEventGetLocation(ev);
	CFRelease(ev);
	*outX = (int)pt.x;
	*outY = (int)pt.y;
	return 1;
}

typedef struct {
	int x, y, w, h;
} SRWinRect;

static int srGetVisibleWindows(SRWinRect *outBuf, int maxCount, int selfPid) {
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
*/
import "C"

import (
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"
)

type darwinHost struct {
	cb Callbacks
}

var globalDarwinHost *darwinHost

//export goSnapRecDarwinAction
func goSnapRecDarwinAction(actionId C.int) {
	h := globalDarwinHost
	if h == nil {
		return
	}
	switch int(actionId) {
	case 1:
		go h.cb.OnAction("screenshot")
	case 2:
		go h.cb.OnAction("record")
	case 3:
		go h.cb.OnAction("settings")
	case 4:
		go h.cb.OnAction("home")
	case 5:
		go h.cb.OnQuit()
	}
}

//export goSnapRecDarwinIsZH
func goSnapRecDarwinIsZH() C.int {
	h := globalDarwinHost
	if h != nil && h.cb.GetLanguage != nil {
		if strings.HasPrefix(strings.ToLower(h.cb.GetLanguage()), "zh") {
			return 1
		}
	}
	return 0
}

func StartHost(cb Callbacks) Host {
	h := &darwinHost{cb: cb}
	globalDarwinHost = h
	var ptr unsafe.Pointer
	if len(TrayIconPNG) > 0 {
		ptr = unsafe.Pointer(&TrayIconPNG[0])
	}
	C.srInitTrayAndHotkeys(ptr, C.int(len(TrayIconPNG)))
	h.UpdateHotkeys(cb.InitialSnapHK, cb.InitialRecHK)
	return h
}

func (h *darwinHost) UpdateHotkeys(snapKey, recordKey string) {
	sm, sc, sok := parseDarwinHotkey(snapKey)
	rm, rc, rok := parseDarwinHotkey(recordKey)
	sFlag, rFlag := C.int(0), C.int(0)
	if sok {
		sFlag = 1
	}
	if rok {
		rFlag = 1
	}
	C.srUpdateHotkeys(C.uint(sm), C.uint(sc), sFlag, C.uint(rm), C.uint(rc), rFlag)
}

func (h *darwinHost) ShowRecordBorder(x, y, w, hgt int) {
	C.srShowRecordBorder(C.int(x), C.int(y), C.int(w), C.int(hgt))
}

func (h *darwinHost) HideRecordBorder() {
	C.srHideRecordBorder()
}

func (h *darwinHost) SetOverlayWindowMode(frameless bool, excludeFromCapture bool) {
	f, e := C.int(0), C.int(0)
	if frameless {
		f = 1
	}
	if excludeFromCapture {
		e = 1
	}
	C.srSetOverlayWindowMode(f, e)
}

func (h *darwinHost) SetOverlayWindowBounds(x, y, w, hgt int) bool {
	C.srSetOverlayWindowBounds(C.int(x), C.int(y), C.int(w), C.int(hgt))
	return true
}

func (h *darwinHost) SetLongCaptureClickGuard(enabled bool) {}

func (h *darwinHost) GetWorkArea() (int, int, int, int, bool) {
	return 0, 0, 0, 0, false
}

func (h *darwinHost) GetPrimaryScale() float64 {
	return 1.0
}

func (h *darwinHost) ForceForeground() {
	C.srForceForeground()
}

func (h *darwinHost) Stop() {
	C.srStopAll()
}

// SetAutoStart manages a macOS LaunchAgent plist in ~/Library/LaunchAgents/.
func SetAutoStart(enabled bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	agentsDir := filepath.Join(home, "Library", "LaunchAgents")
	plistPath := filepath.Join(agentsDir, "com.snaprec.app.plist")

	if !enabled {
		_ = os.Remove(plistPath)
		return nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(agentsDir, 0755); err != nil {
		return err
	}

	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>com.snaprec.app</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>--minimized</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`, exePath)
	return os.WriteFile(plistPath, []byte(plist), 0644)
}

func CopyPNGToClipboard(pngData []byte) error {
	if len(pngData) == 0 {
		return fmt.Errorf("empty png")
	}
	if C.srCopyPNGClipboard(unsafe.Pointer(&pngData[0]), C.int(len(pngData))) == 0 {
		return fmt.Errorf("NSPasteboard copy failed")
	}
	return nil
}

func OpenFolder(dir string) error {
	return exec.Command("open", dir).Start()
}

func DrawCursorOnImage(img *image.RGBA, originX, originY int) {
	var cx, cy C.int
	if C.srGetCursorPos(&cx, &cy) == 0 {
		return
	}
	DrawPointerSprite(img, int(cx)-originX, int(cy)-originY)
}

func GetVisibleWindows(ox, oy, ow, oh int) []WindowRect {
	const maxWins = 128
	buf := make([]C.SRWinRect, maxWins)
	n := int(C.srGetVisibleWindows(&buf[0], maxWins, C.int(os.Getpid())))
	res := make([]WindowRect, 0, n)
	for i := 0; i < n; i++ {
		x1 := int(buf[i].x)
		y1 := int(buf[i].y)
		x2 := x1 + int(buf[i].w)
		y2 := y1 + int(buf[i].h)
		if x1 < ox {
			x1 = ox
		}
		if y1 < oy {
			y1 = oy
		}
		if x2 > ox+ow {
			x2 = ox + ow
		}
		if y2 > oy+oh {
			y2 = oy + oh
		}
		if x2-x1 >= 48 && y2-y1 >= 48 {
			res = append(res, WindowRect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1})
		}
	}
	return res
}

func parseDarwinHotkey(s string) (uint32, uint32, bool) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(s)), "+")
	var mods uint32
	var keyCode uint32
	foundKey := false

	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch p {
		case "CTRL", "CONTROL":
			mods |= uint32(C.controlKey)
		case "SHIFT":
			mods |= uint32(C.shiftKey)
		case "ALT", "OPTION":
			mods |= uint32(C.optionKey)
		case "CMD", "META", "SUPER", "WIN":
			mods |= uint32(C.cmdKey)
		default:
			if kc, ok := darwinKeyMap[p]; ok {
				keyCode = kc
				foundKey = true
			}
		}
	}
	return mods, keyCode, foundKey
}

var darwinKeyMap = map[string]uint32{
	"A": 0x00, "S": 0x01, "D": 0x02, "F": 0x03, "H": 0x04, "G": 0x05, "Z": 0x06, "X": 0x07,
	"C": 0x08, "V": 0x09, "B": 0x0B, "Q": 0x0C, "W": 0x0D, "E": 0x0E, "R": 0x0F, "Y": 0x10,
	"T": 0x11, "1": 0x12, "2": 0x13, "3": 0x14, "4": 0x15, "6": 0x16, "5": 0x17, "9": 0x19,
	"7": 0x1A, "8": 0x1C, "0": 0x1D, "O": 0x1F, "U": 0x20, "I": 0x22, "P": 0x23, "L": 0x25,
	"J": 0x26, "K": 0x28, "N": 0x2D, "M": 0x2E,
	"F1": 0x7A, "F2": 0x78, "F3": 0x63, "F4": 0x76, "F5": 0x60, "F6": 0x61,
	"F7": 0x62, "F8": 0x64, "F9": 0x65, "F10": 0x6D, "F11": 0x67, "F12": 0x6F,
}
