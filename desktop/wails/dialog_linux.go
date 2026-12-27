package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>

typedef struct {
  GtkMessageType type;
  const char *message;
  const char *option;
  gboolean accepted;
  gboolean checked;
  char *value;
  GAsyncQueue *done;
} Prompt;

// Wails bindings run on worker threads. Keep GTK widgets and all input
// handling on the main loop, including the nested modal dialog.
static gboolean show_prompt(gpointer data) {
  Prompt *p = data;
  GList *windows = gtk_window_list_toplevels();
  GtkWindow *owner = NULL;
  for (GList *w=windows; w; w=w->next) {
    if (gtk_widget_get_visible(w->data) && !GTK_IS_DIALOG(w->data)) {
      owner = GTK_WINDOW(w->data);
      break;
    }
  }
  g_list_free(windows);
  if (!owner) {
    g_async_queue_push(p->done, p);
    return G_SOURCE_REMOVE;
  }
  GtkWidget *dialog = gtk_message_dialog_new(owner, GTK_DIALOG_MODAL | GTK_DIALOG_DESTROY_WITH_PARENT,
      p->type, GTK_BUTTONS_NONE, "%s", "OWHome");
  gtk_message_dialog_format_secondary_text(GTK_MESSAGE_DIALOG(dialog), "%s", p->message);
  GtkDialog *d = GTK_DIALOG(dialog);
  GtkWidget *entry = NULL, *check = NULL;
  if (p->type == GTK_MESSAGE_INFO) {
    gtk_dialog_add_button(d, "ОК", GTK_RESPONSE_OK);
    GList *children = gtk_container_get_children(GTK_CONTAINER(gtk_message_dialog_get_message_area(GTK_MESSAGE_DIALOG(dialog))));
    for (GList *w=children; w; w=w->next) {
      if (GTK_IS_LABEL(w->data)) gtk_label_set_selectable(GTK_LABEL(w->data), TRUE);
    }
    g_list_free(children);
  } else {
    gtk_dialog_add_buttons(d, "Отмена", GTK_RESPONSE_CANCEL, "Продолжить", GTK_RESPONSE_OK, NULL);
    gtk_dialog_set_default_response(d, GTK_RESPONSE_CANCEL);
  }
  if (p->type == GTK_MESSAGE_OTHER) {
    GtkBox *box = GTK_BOX(gtk_message_dialog_get_message_area(GTK_MESSAGE_DIALOG(dialog)));
    entry = gtk_entry_new();
    gtk_entry_set_visibility(GTK_ENTRY(entry), FALSE);
    gtk_entry_set_input_purpose(GTK_ENTRY(entry), GTK_INPUT_PURPOSE_PASSWORD);
    gtk_entry_set_max_length(GTK_ENTRY(entry), 4096);
    gtk_entry_set_activates_default(GTK_ENTRY(entry), TRUE);
    gtk_dialog_set_default_response(d, GTK_RESPONSE_OK);
    gtk_box_pack_start(box, entry, FALSE, FALSE, 4);
    if (*p->option) {
      check = gtk_check_button_new_with_label(p->option);
      gtk_box_pack_start(box, check, FALSE, FALSE, 4);
    }
    gtk_widget_grab_focus(entry);
  }
  gtk_widget_show_all(dialog);
  p->accepted = gtk_dialog_run(d) == GTK_RESPONSE_OK;
  if (entry && p->accepted) {
    p->value = g_strdup(gtk_entry_get_text(GTK_ENTRY(entry)));
    p->checked = check && gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(check));
    gtk_entry_set_text(GTK_ENTRY(entry), "");
  }
  gtk_widget_destroy(dialog);
  g_async_queue_push(p->done, p);
  return G_SOURCE_REMOVE;
}

static Prompt ask(GtkMessageType type, const char *message, const char *option) {
  Prompt p = {.type=type, .message=message, .option=option, .done=g_async_queue_new()};
  g_idle_add(show_prompt, &p);
  g_async_queue_pop(p.done);
  g_async_queue_unref(p.done);
  return p;
}
*/
import "C"

import (
	"unsafe"
)

func prompt(kind C.GtkMessageType, message, option string) (bool, string, bool) {
	msg, opt := C.CString(message), C.CString(option)
	defer C.free(unsafe.Pointer(msg))
	defer C.free(unsafe.Pointer(opt))
	result := C.ask(kind, msg, opt)
	if result.value == nil {
		return result.accepted != 0, "", false
	}
	defer C.g_free(C.gpointer(result.value))
	value := C.GoString(result.value)
	clear(unsafe.Slice((*byte)(unsafe.Pointer(result.value)), len(value)))
	return result.accepted != 0, value, result.checked != 0
}

func confirm(message string) bool {
	ok, _, _ := prompt(C.GTK_MESSAGE_QUESTION, message, "")
	return ok
}
func notice(message string) { prompt(C.GTK_MESSAGE_INFO, message, "") }
func secret(message, option string) (string, bool) {
	_, value, checked := prompt(C.GTK_MESSAGE_OTHER, message, option)
	return value, checked
}
