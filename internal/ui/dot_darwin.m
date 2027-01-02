#include <stdbool.h>
#import <AppKit/AppKit.h>
#import <QuartzCore/QuartzCore.h>
#include "_cgo_export.h"

static double height(void) { return NSScreen.screens[0].frame.size.height; } // AppKit counts from the bottom of this one

static void seeThrough(NSView *view) {
	if ([view isKindOfClass:NSClassFromString(@"WKWebView")]) [view setValue:@NO forKey:@"drawsBackground"];
	for (NSView *child in view.subviews) seeThrough(child);
}

// The dot and the bar are dragged here and not by their pages, so that they follow the pointer without delay.
static void follow(NSWindow *dot, NSWindow *bar) {
	static NSWindow *pressed;
	static BOOL moved, sorts, sorting;
	static NSPoint from, origin;
	static NSRect home;
	[NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown | NSEventMaskLeftMouseDragged | NSEventMaskLeftMouseUp
		handler:^NSEvent *(NSEvent *event) {
			NSWindow *w = event.window;
			if (w != dot && w != bar) return event;
			NSPoint at = NSEvent.mouseLocation;
			if (event.type == NSEventTypeLeftMouseDown) {
				if (event.modifierFlags & NSEventModifierFlagControl) return event; // a right-click
				pressed = w;
				moved = sorting = NO;
				sorts = w == bar && barSorts();
				from = at;
				origin = w.frame.origin;
				home = w.screen.frame;
				if (w == bar) return event; // its page knows what was clicked
				dotPressed();
				return nil;
			}
			if (pressed != w) return event;
			if (sorting) return event; // its page moves the item
			if (event.type == NSEventTypeLeftMouseDragged) {
				if (!moved && sorts && hypot(at.x - from.x, at.y - from.y) >= 5 && fabs(at.x - from.x) > fabs(at.y - from.y)) {
					sorting = YES;
					barSorting();
					return event;
				}
				if (!moved && hypot(at.x - from.x, at.y - from.y) >= 5) {
					moved = YES;
					if (w == bar) barPressed();
					else dotDragged();
				}
				// The bar only goes up and down, unless it is taken to another screen.
				CGFloat x = w == bar && NSPointInRect(at, home) ? 0 : at.x - from.x;
				if (moved) [w setFrameOrigin:NSMakePoint(origin.x + x, origin.y + at.y - from.y)];
				return nil;
			}
			pressed = nil;
			if (w == dot) {
				if (moved) dotDropped(NSMidX(dot.frame), height() - NSMidY(dot.frame));
				else dotClicked();
				return nil;
			}
			if (!moved) return event;
			barDropped(at.x, height() - at.y);
			// The page was told of the press. The button comes up far away from it, so that is no click.
			return [NSEvent mouseEventWithType:NSEventTypeLeftMouseUp location:NSMakePoint(-10000, -10000) modifierFlags:0 timestamp:event.timestamp
				windowNumber:event.windowNumber context:nil eventNumber:event.eventNumber clickCount:0 pressure:0];
		}];
}

void dotPrepare(void *dot, void *bar, void *tip, void *ripple, void *card, void *list, void *sub) {
	NSWindow *d = (NSWindow *)dot, *b = (NSWindow *)bar, *t = (NSWindow *)tip, *r = (NSWindow *)ripple, *c = (NSWindow *)card;
	NSWindow *l = (NSWindow *)list, *s = (NSWindow *)sub;
	dispatch_async(dispatch_get_main_queue(), ^{
		for (NSWindow *w in @[d, b, t, r, c, l, s]) seeThrough(w.contentView);
		t.level = NSFloatingWindowLevel + 1; // the bar unrolls from under it
		d.level = NSFloatingWindowLevel + 2; // and the strip starts below the dot
		r.ignoresMouseEvents = YES;
		// The system would make them grow and shrink a little as they come and go, with what is in them.
		for (NSWindow *w in @[d, b, t, c, l, s]) w.animationBehavior = NSWindowAnimationBehaviorNone;
		follow(d, b);
	});
}

void clearWindow(void *window) {
	NSWindow *w = (NSWindow *)window;
	dispatch_async(dispatch_get_main_queue(), ^{
		seeThrough(w.contentView);
		w.animationBehavior = NSWindowAnimationBehaviorNone;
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

// setFrame is for one step: Wails would animate the size, and then change the position.
void setFrame(void *window, double x, double y, double w, double h) {
	void (^set)(void) = ^{ [(NSWindow *)window setFrame:NSMakeRect(x, height() - y - h, w, h) display:YES animate:NO]; };
	if (NSThread.isMainThread) set();
	else dispatch_sync(dispatch_get_main_queue(), set);
}

// crop shows a part of a page. The page keeps its size and its place on the screen, so nothing in it moves or is drawn
// again when the part changes. Both are in points from the top left; the room is what the page takes.
void crop(void *window, double x, double y, double w, double h, double roomX, double roomY, double roomW, double roomH) {
	void (^set)(void) = ^{
		NSWindow *part = (NSWindow *)window;
		[CATransaction begin];
		[CATransaction setDisableActions:YES];
		for (NSView *view in part.contentView.subviews) view.autoresizingMask = NSViewNotSizable;
		[part setFrame:NSMakeRect(x, height() - y - h, w, h) display:NO animate:NO];
		for (NSView *view in part.contentView.subviews) view.frame = NSMakeRect(roomX - x, y + h - roomY - roomH, roomW, roomH);
		[CATransaction commit];
	};
	if (NSThread.isMainThread) set();
	else dispatch_sync(dispatch_get_main_queue(), set);
}
