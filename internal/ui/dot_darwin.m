#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>
#include "_cgo_export.h"

static double height(void) { return NSScreen.screens[0].frame.size.height; } // AppKit counts from the bottom of this one

static void seeThrough(NSView *view) {
	if ([view isKindOfClass:NSClassFromString(@"WKWebView")]) [view setValue:@NO forKey:@"drawsBackground"];
	for (NSView *child in view.subviews) seeThrough(child);
}

// The dot is dragged here and not by its page, so that it follows the pointer without delay.
static void follow(NSWindow *dot) {
	static BOOL pressed, moved;
	static NSPoint from, origin;
	[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown | NSEventMaskLeftMouseDragged | NSEventMaskLeftMouseUp
		handler:^NSEvent *(NSEvent *event) {
			if (event.window != dot) return event;
			NSPoint at = NSEvent.mouseLocation;
			if (event.type == NSEventTypeLeftMouseDown) {
				if (event.modifierFlags & NSEventModifierFlagControl) return event; // a right-click
				pressed = YES;
				moved = NO;
				from = at;
				origin = dot.frame.origin;
				dotPressed();
				return nil;
			}
			if (!pressed) return event;
			if (event.type == NSEventTypeLeftMouseDragged) {
				moved = moved || hypot(at.x - from.x, at.y - from.y) >= 5;
				if (moved) [dot setFrameOrigin:NSMakePoint(origin.x + at.x - from.x, origin.y + at.y - from.y)];
				return nil;
			}
			pressed = NO;
			if (moved) dotDropped(NSMidX(dot.frame), height() - NSMidY(dot.frame));
			else dotClicked();
			return nil;
		}];
}

void dotPrepare(void *dot, void *bar, void *tip, void *ripple) {
	NSWindow *d = (NSWindow *)dot, *b = (NSWindow *)bar, *t = (NSWindow *)tip, *r = (NSWindow *)ripple;
	dispatch_async(dispatch_get_main_queue(), ^{
		for (NSWindow *w in @[d, b, t, r]) seeThrough(w.contentView);
		d.level = t.level = NSFloatingWindowLevel + 1; // the bar unrolls from under it
		t.ignoresMouseEvents = r.ignoresMouseEvents = YES;
		follow(d);
	});
}

void dotGlide(void *window, double x, double y, double seconds) {
	NSWindow *w = (NSWindow *)window;
	dispatch_async(dispatch_get_main_queue(), ^{
		NSRect to = w.frame;
		to.origin = NSMakePoint(x, height() - y - to.size.height);
		[NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
			context.duration = seconds;
			context.timingFunction = [CAMediaTimingFunction functionWithControlPoints:0.2 :0.9 :0.3 :1];
			[w.animator setFrame:to display:YES];
		}];
	});
}
