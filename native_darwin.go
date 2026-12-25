package main

/*
#cgo LDFLAGS: -framework CoreGraphics -framework AppKit
#cgo CFLAGS: -x objective-c
#import <AppKit/AppKit.h>
#import <objc/runtime.h>

static void pointerAt(double *x, double *y) {
	CGEventRef e = CGEventCreate(NULL);
	CGPoint p = CGEventGetLocation(e);
	CFRelease(e);
	*x = p.x; *y = p.y;
}

static BOOL yes(id self, SEL cmd, NSEvent *event) { return YES; }

static void patch(NSView *view) {
	if ([view isKindOfClass:NSClassFromString(@"WKWebView")])
		class_replaceMethod([view class], @selector(acceptsFirstMouse:), (IMP)yes, "c@:@");
	for (NSView *child in view.subviews) patch(child);
}

// Without this the first click on an unfocused window only selects the window.
static void acceptFirstClick(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		for (NSWindow *w in NSApp.windows) patch(w.contentView);
	});
}
*/
import "C"

import "os/exec"

func pointer() (int, int) {
	var x, y C.double
	C.pointerAt(&x, &y)
	return int(x), int(y)
}

func allowFirstClick() { C.acceptFirstClick() }

func openURL(link string) error { return exec.Command("/usr/bin/open", link).Run() }
