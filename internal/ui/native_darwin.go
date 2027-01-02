package ui

/*
#cgo LDFLAGS: -framework CoreGraphics -framework AppKit
#cgo CFLAGS: -x objective-c
#import <AppKit/AppKit.h>
#import <dlfcn.h>
#import <objc/runtime.h>

static void pointerAt(double *x, double *y) {
	CGEventRef e = CGEventCreate(NULL);
	CGPoint p = CGEventGetLocation(e);
	CFRelease(e);
	*x = p.x; *y = p.y;
}

static bool calm(void) { return NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion; }

static BOOL yes(id self, SEL cmd, NSEvent *event) { return YES; }

static void patch(NSView *view) {
	if ([view isKindOfClass:NSClassFromString(@"WKWebView")])
		class_replaceMethod([view class], @selector(acceptsFirstMouse:), (IMP)yes, "c@:@");
	for (NSView *child in view.subviews) patch(child);
}

// macOS ignores the cursor of an app that isn't in front, as this one never is, unless it sets a property that Apple
// doesn't document. If that ever goes away, the arrow just stays.
static void cursor(int shape) {
	dispatch_async(dispatch_get_main_queue(), ^{
		static dispatch_once_t once;
		dispatch_once(&once, ^{
			int (*connection)(void) = dlsym(RTLD_DEFAULT, "CGSMainConnectionID");
			int (*set)(int, int, CFStringRef, CFTypeRef) = dlsym(RTLD_DEFAULT, "CGSSetConnectionProperty");
			if (connection && set) set(connection(), connection(), CFSTR("SetsCursorInBackground"), kCFBooleanTrue);
		});
		NSCursor *c = NSCursor.arrowCursor;
		if (shape == 1) c = NSCursor.pointingHandCursor;
		if (shape == 2) c = NSCursor.resizeLeftRightCursor;
		if (shape == 3) c = NSCursor.resizeUpDownCursor;
		if (shape > 3) { // these have no public name before macOS 15
			SEL s = NSSelectorFromString(shape == 4 ? @"_windowResizeNorthWestSouthEastCursor" : @"_windowResizeNorthEastSouthWestCursor");
			c = [NSCursor respondsToSelector:s] ? [NSCursor performSelector:s] : NSCursor.crosshairCursor;
		}
		[c set];
	});
}

static void frame(void *window, int theme) {
	NSWindow *w = (NSWindow *)window;
	dispatch_async(dispatch_get_main_queue(), ^{
		w.appearance = theme == 0 ? nil : [NSAppearance appearanceNamed:theme == 1 ? NSAppearanceNameAqua : NSAppearanceNameDarkAqua];
	});
}

static void prepare(void *window, bool overFullScreen, double radius) {
	NSWindow *w = (NSWindow *)window;
	dispatch_async(dispatch_get_main_queue(), ^{
		// Without this the first click on an unfocused window only selects the window.
		patch(w.contentView);
		// Wails makes the page a pixel larger than its window, so its middle and its right end would be off.
		for (NSView *view in w.contentView.subviews)
			if (view.autoresizingMask != NSViewNotSizable) view.frame = w.contentView.bounds; // else see crop
		// Round, like the pages' own border.
		w.opaque = NO;
		w.backgroundColor = NSColor.clearColor;
		w.contentView.wantsLayer = YES;
		w.contentView.layer.cornerRadius = radius;
		w.contentView.layer.masksToBounds = YES;
		w.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces | NSWindowCollectionBehaviorStationary |
			NSWindowCollectionBehaviorIgnoresCycle |
			(overFullScreen ? NSWindowCollectionBehaviorFullScreenAuxiliary : NSWindowCollectionBehaviorFullScreenNone);
	});
}
*/
import "C"

import (
	"cmp"
	"os"
	"os/exec"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ewilazarus/chyron/internal/bar"
)

// calm is true if the user asked the system to reduce motion.
func calm() bool { return bool(C.calm()) }

func pointer() (int, int) {
	var x, y C.double
	C.pointerAt(&x, &y)
	return int(x), int(y)
}

// cursor shows the arrow, a pointing hand, or how an edge can move: 2 is sideways, 3 up and down, 4 like \ and 5 like /.
func cursor(shape int) { C.cursor(C.int(shape)) }

// roundCorners is for systems that round windows themselves.
func roundCorners(*application.WebviewWindow, bool) {}

// frame gives what the system draws of a window its theme.
func frame(w *application.WebviewWindow, theme string, _ bool) {
	if p := w.NativeWindow(); p != nil {
		C.frame(p, C.int(map[string]int{"light": 1, "dark": 2}[theme]))
	}
}

// radii says how round the bar and a list are.
func radii(height int) (bar, list int) { return height / 2, 12 }

// prepare makes a window take the first click, and sets whether it shows over full-screen apps.
func prepare(w *application.WebviewWindow, overFullScreen bool, radius int) {
	if p := w.NativeWindow(); p != nil {
		C.prepare(p, C.bool(overFullScreen), C.double(radius))
	}
}

// raise is for systems where showing a window puts it behind the others.
func raise(*application.WebviewWindow) {}

// front and giveBack are for systems where the bar can end up with the keyboard focus.
func front() uintptr { return 0 }

func (w *windows) giveBack(uintptr) {}

// covered is for systems where the bar has to step aside by itself.
func covered(bar.Rect) bool { return false }

func openURL(link string) error { return exec.Command("/usr/bin/open", link).Run() }

// shell uses the user's own login shell, so that commands are found: an app starts with a bare PATH.
func shell(command string) *exec.Cmd {
	return exec.Command(cmp.Or(os.Getenv("SHELL"), "/bin/zsh"), "-l", "-c", command)
}

// screenNames is for Windows; the Mac's names are good.
func screenNames(names []string) []string { return names }
