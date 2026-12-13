#!/usr/bin/env python3
"""Draw the native frame separately from the page tested by check-window-frame."""
from pathlib import Path
import sys

import cairo
import gi

gi.require_version("Gdk", "3.0")
gi.require_version("Gtk", "3.0")
from gi.repository import Gdk, Gtk

screen = Gdk.Screen.get_default()
assert screen.is_composited(), "the native alpha path requires a compositor"
visual = screen.get_rgba_visual()
assert visual is not None, "the test display needs an RGBA visual"
provider = Gtk.CssProvider()
provider.load_from_path(str(Path(__file__).resolve().parents[1] / "cmd/messenger/window_gtk_linux.css"))
Gtk.StyleContext.add_provider_for_screen(screen, provider, Gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
Gtk.Settings.get_default().set_property("gtk-enable-animations", False)


def check(dark, inactive):
    Gtk.Settings.get_default().set_property("gtk-application-prefer-dark-theme", dark)
    window = Gtk.Window()
    window.set_visual(visual)
    window.set_app_paintable(True)
    window.get_style_context().add_class("am-alpha")
    title = Gtk.Box()
    title.get_style_context().add_class("am-no-title")
    window.set_titlebar(title)
    # An opaque center confirms GTK actually drew the window. Everything
    # around it must be clear, including the native decoration and shadow.
    child = Gtk.DrawingArea()
    child.set_size_request(240, 160)

    def draw_center(widget, ctx):
        ctx.set_source_rgb(1, 1, 1)
        ctx.rectangle(100, 60, 40, 40)
        ctx.fill()
        return True

    child.connect("draw", draw_center)
    window.add(child)
    window.show_all()
    while Gtk.events_pending():
        Gtk.main_iteration_do(False)
    if inactive:
        window.set_state_flags(Gtk.StateFlags.BACKDROP, False)
    else:
        window.unset_state_flags(Gtk.StateFlags.BACKDROP)
    assert bool(window.get_state_flags() & Gtk.StateFlags.BACKDROP) == inactive
    surface = cairo.ImageSurface(cairo.FORMAT_ARGB32, window.get_allocated_width(), window.get_allocated_height())
    window.draw(cairo.Context(surface))
    surface.flush()
    offset = 3 if sys.byteorder == "little" else 0
    alpha = bytes(surface.get_data())[offset::4]
    window.destroy()
    assert alpha.count(255) == 1600 and sum(alpha) == 1600 * 255, (dark, inactive, sum(alpha))


for dark in (False, True):
    for inactive in (False, True):
        check(dark, inactive)
print("GTK active and inactive frames are transparent in both themes")
