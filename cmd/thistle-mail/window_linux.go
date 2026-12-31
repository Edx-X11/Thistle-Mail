//go:build linux && cgo

package main

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdlib.h>
#include <string.h>

// GTK and WebKitGTK are looked up when the app starts instead of linked, so one program runs whether they're
// installed or not. Without them it opens in a browser.
typedef void *P;
extern int  goPolicy(char *uri, int newWindow);
extern void goSave(char *name, char *out, int size);

static P gtk, wk, app_window, view;
#define F(lib, ret, name, ...) static ret (*name)(__VA_ARGS__);
F(gtk, int,  gtk_init_check, int *, char ***)
F(gtk, P,    gtk_window_new, int)
F(gtk, void, gtk_window_set_title, P, const char *)
F(gtk, void, gtk_window_set_default_size, P, int, int)
F(gtk, void, gtk_window_set_icon_name, P, const char *)
F(gtk, void, gtk_window_present, P)
F(gtk, void, gtk_container_add, P, P)
F(gtk, void, gtk_widget_show_all, P)
F(gtk, void, gtk_main, void)
F(gtk, void, gtk_main_quit, void)
F(gtk, unsigned long, g_signal_connect_data, P, const char *, P, P, P, int)
F(gtk, unsigned, g_idle_add, P, P)
F(gtk, void, g_free, P)
F(gtk, P,    g_filename_to_uri, const char *, const char *, P)
F(gtk, void, g_set_prgname, const char *)
F(wk,  P,    webkit_web_view_new, void)
F(wk,  void, webkit_web_view_load_uri, P, const char *)
F(wk,  P,    webkit_web_view_get_settings, P)
F(wk,  P,    webkit_web_view_get_context, P)
F(wk,  void, webkit_settings_set_enable_webrtc, P, int)
F(wk,  void, webkit_settings_set_enable_developer_extras, P, int)
F(wk,  P,    webkit_navigation_policy_decision_get_navigation_action, P)
F(wk,  P,    webkit_navigation_action_get_request, P)
F(wk,  const char *, webkit_uri_request_get_uri, P)
F(wk,  void, webkit_policy_decision_ignore, P)
F(wk,  void, webkit_download_set_destination, P, const char *)
F(wk,  void, webkit_permission_request_allow, P)
F(wk,  P,    webkit_notification_permission_request_get_type, void)
F(gtk, int,  g_type_check_instance_is_a, P, P)

static int load(void) {
	static int done; if (done) return done > 0; done = -1;
	gtk = dlopen("libgtk-3.so.0", RTLD_NOW | RTLD_GLOBAL);
	wk = dlopen("libwebkit2gtk-4.1.so.0", RTLD_NOW | RTLD_GLOBAL);
	if (!wk) wk = dlopen("libwebkit2gtk-4.0.so.37", RTLD_NOW | RTLD_GLOBAL);
	if (!gtk || !wk) return 0;
#define L(lib, name) if (!(name = dlsym(lib, #name))) return 0;
#define O(lib, name) name = dlsym(lib, #name);
	L(gtk, gtk_init_check) L(gtk, gtk_window_new) L(gtk, gtk_window_set_title) L(gtk, gtk_window_set_default_size) L(gtk, gtk_window_set_icon_name) L(gtk, gtk_window_present) L(gtk, gtk_container_add) L(gtk, gtk_widget_show_all) L(gtk, gtk_main) L(gtk, gtk_main_quit)
	L(gtk, g_signal_connect_data) L(gtk, g_idle_add) L(gtk, g_free) L(gtk, g_filename_to_uri) L(gtk, g_set_prgname) L(gtk, g_type_check_instance_is_a)
	L(wk, webkit_web_view_new) L(wk, webkit_web_view_load_uri) L(wk, webkit_web_view_get_settings) L(wk, webkit_web_view_get_context) L(wk, webkit_settings_set_enable_developer_extras)
	L(wk, webkit_navigation_policy_decision_get_navigation_action) L(wk, webkit_navigation_action_get_request) L(wk, webkit_uri_request_get_uri) L(wk, webkit_policy_decision_ignore)
	L(wk, webkit_download_set_destination) L(wk, webkit_permission_request_allow) L(wk, webkit_notification_permission_request_get_type)
	O(wk, webkit_settings_set_enable_webrtc)
	done = 1; return 1;
}
static int ready(void) { return load() && gtk_init_check(0, 0); }

static int policy(P v, P decision, int type, P d) {
	if (type > 1) return 0; // 0: this window, 1: a new one, 2: a reply
	const char *u = webkit_uri_request_get_uri(webkit_navigation_action_get_request(webkit_navigation_policy_decision_get_navigation_action(decision)));
	if (!goPolicy((char *)u, type)) return 0;
	webkit_policy_decision_ignore(decision);
	return 1;
}
static int destination(P download, const char *name, P d) {
	char out[4096]; goSave((char *)name, out, sizeof out);
	char *u = g_filename_to_uri(out, 0, 0);
	if (u) { webkit_download_set_destination(download, u); g_free(u); }
	return 1;
}
static void started(P context, P download, P d) { g_signal_connect_data(download, "decide-destination", destination, 0, 0, 0); }
static int permission(P v, P request, P d) {
	if (!g_type_check_instance_is_a(request, webkit_notification_permission_request_get_type())) return 0;
	webkit_permission_request_allow(request); return 1;
}
static int come(P d) { if (app_window) gtk_window_present(app_window); return 0; }
static int bye(P d) { gtk_main_quit(); return 0; }
static void comeLater(void) { g_idle_add(come, 0); }
static void byeLater(void) { g_idle_add(bye, 0); }

static void run(const char *url) {
	g_set_prgname("xyz.etworks.thistle.mail");
	app_window = gtk_window_new(0); view = webkit_web_view_new();
	gtk_window_set_title(app_window, "Thistle Mail"); gtk_window_set_default_size(app_window, 1240, 800); gtk_window_set_icon_name(app_window, "thistle-mail");
	P s = webkit_web_view_get_settings(view);
	if (webkit_settings_set_enable_webrtc) webkit_settings_set_enable_webrtc(s, 1);
	webkit_settings_set_enable_developer_extras(s, 0);
	g_signal_connect_data(app_window, "destroy", gtk_main_quit, 0, 0, 0);
	g_signal_connect_data(view, "decide-policy", policy, 0, 0, 0);
	g_signal_connect_data(view, "permission-request", permission, 0, 0, 0);
	g_signal_connect_data(webkit_web_view_get_context(view), "download-started", started, 0, 0, 0);
	gtk_container_add(app_window, view); webkit_web_view_load_uri(view, url); gtk_widget_show_all(app_window); gtk_main(); app_window = 0;
}
*/
import "C"

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"
)

var home string // the app's own address

func canWindow() bool {
	return os.Getenv("DISPLAY")+os.Getenv("WAYLAND_DISPLAY") != "" && C.ready() != 0
}

func window(u string, browser bool) error {
	if browser {
		return inBrowser(u)
	}
	home, _, _ = strings.Cut(u, "?")
	c := C.CString(u)
	defer C.free(unsafe.Pointer(c))
	C.run(c)
	return nil
}
func show() { C.comeLater() }
func quit() { C.byeLater() }

//export goPolicy
func goPolicy(u *C.char, fresh C.int) C.int {
	s := C.GoString(u)
	if fresh == 0 && (strings.HasPrefix(s, home) || strings.HasPrefix(s, "about:")) {
		return 0
	}
	if strings.HasPrefix(s, "mailto:") {
		go write(s)
	} else {
		open(s)
	}
	return 1
}

//export goSave
func goSave(name *C.char, out *C.char, size C.int) {
	dir := ""
	if b, err := exec.Command("xdg-user-dir", "DOWNLOAD").Output(); err == nil {
		dir = strings.TrimSpace(string(b))
	}
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	n := filepath.Base(C.GoString(name))
	if n == "." || n == "/" || n == ".." {
		n = "attachment"
	}
	p := filepath.Join(dir, n)
	ext := filepath.Ext(n)
	for i := 2; ; i++ { // never over something that's already there
		if _, err := os.Lstat(p); err != nil {
			break
		}
		p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(n, ext), i, ext))
	}
	b := append([]byte(p), 0)
	if len(b) > int(size) {
		b = append([]byte(filepath.Join(dir, "attachment")), 0)
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), int(size)), b)
}

func complain(err error) {
	fmt.Fprintln(os.Stderr, "Thistle Mail: "+err.Error())
	if os.Getenv("DISPLAY")+os.Getenv("WAYLAND_DISPLAY") != "" { // opened from an icon, nobody sees the line above
		exec.Command("notify-send", "Thistle Mail", err.Error()).Run()
	}
}
