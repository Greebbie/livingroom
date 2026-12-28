package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static void fillWindow(void* window, int r, int g, int b) {
	NSView* content = [(NSWindow*)window contentView];
	NSColor* paper = [NSColor colorWithSRGBRed:r / 255.0 green:g / 255.0 blue:b / 255.0 alpha:1];
	for (NSView* v in content.subviews) {
		v.frame = content.bounds;
		if (![v isKindOfClass:[WKWebView class]]) continue;
		if (@available(macOS 12.0, *)) ((WKWebView*)v).underPageBackgroundColor = paper;
		// Without a public name, so it may go away; then the flash is back, and nothing else.
		@try { [v setValue:@NO forKey:@"drawsBackground"]; } @catch (NSException* e) {}
	}
}

// These are read with the first web view. The owner's choice for this app, if there is one, still counts.
static void typeAsIs(void) {
	[[NSUserDefaults standardUserDefaults] registerDefaults:@{
		@"WebAutomaticQuoteSubstitutionEnabled": @NO, @"WebAutomaticDashSubstitutionEnabled": @NO, @"WebAutomaticTextReplacementEnabled": @NO}];
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// macOS turns -- into a dash and straight quotes into curly ones while one
// types, also in a web view. That breaks every command and every JSON file.
func init() { C.typeAsIs() }

// fixFrame makes the web view exactly as large as the window. Wails 3.2.0
// creates it one point larger, which cuts off the top row and shifts the page
// by half a point, and half a point of bare window would show.
//
// It also keeps the web view from filling itself with white. When the window
// grows, WebKit shows its own background until the page has painted the new
// part, which is a white flash each time the sheet opens. Now the window shows
// through there, and that has the colour of the paper.
func fixFrame(w *application.WebviewWindow) {
	application.InvokeSync(func() {
		if p := w.NativeWindow(); p != nil {
			C.fillWindow(p, C.int(paper[0]), C.int(paper[1]), C.int(paper[2]))
		}
	})
}
