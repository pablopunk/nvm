package dictation

import (
	"strconv"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// The actions of the microphones page.
const (
	refOpenMicrophones     = "open-microphones"
	refListMicrophoneOrder = "list-microphone-order"
	refReorderMicrophones  = "reorder-microphones"
	refForgetMicrophone    = "forget-microphone"
	microphonesTitle       = "Microphones"
	willUseAccessory       = "Will Use"
	notConnectedAccessory  = "Not Connected"
	systemDefaultSubtitle  = "Used when none above it works"
)

// openMicrophones shows the microphones by priority at once, with the ones last listed; listing them again runs after
// the first paint.
func (e Extension) openMicrophones(ctx api.Context) (api.Result, error) {
	return pushView(ctx, microphoneOrderView(readSettings(ctx).Microphones, e.session.lastListedMicrophones())), nil
}

// listMicrophoneOrder lists the microphones, saves the ones dictation has not seen, and answers the page with them.
func (e Extension) listMicrophoneOrder(ctx api.Context) (api.Result, error) {
	saved, listed := e.listAndLearn(ctx)
	view := microphoneOrderView(saved, listed)
	return api.Result{View: &view}, nil
}

// listAndLearn lists the microphones, remembers them for the next pages, saves the ones not seen yet and publishes the
// one the next dictation records from. It returns the microphones as saved and as listed.
func (e Extension) listAndLearn(ctx api.Context) ([]savedMicrophone, microphoneList) {
	listed := e.session.rememberMicrophones(ctx.Dictation().Devices())
	saved := readSettings(ctx).Microphones
	if listed.known {
		saved = e.learnMicrophones(ctx, listed.devices)
		publishNextMicrophone(ctx, saved, listed.devices)
	}
	return saved, listed
}

// reorderMicrophones saves the order the user put the rows in and shows it.
func (e Extension) reorderMicrophones(ctx api.Context, ids []string) (api.Result, error) {
	return e.changeAndShowMicrophones(ctx, func(saved []savedMicrophone) []savedMicrophone { return inOrder(saved, ids) })
}

// forgetMicrophone drops a disconnected microphone from the order. It comes back at the end if it is listed again.
func (e Extension) forgetMicrophone(ctx api.Context, id string) (api.Result, error) {
	return e.changeAndShowMicrophones(ctx, func(saved []savedMicrophone) []savedMicrophone { return withoutMicrophone(saved, id) })
}

func (e Extension) changeAndShowMicrophones(ctx api.Context, change func([]savedMicrophone) []savedMicrophone) (api.Result, error) {
	if err := e.changeMicrophones(ctx, change); err != nil {
		return api.Result{}, err
	}
	saved, listed := readSettings(ctx).Microphones, e.session.lastListedMicrophones()
	if listed.known {
		publishNextMicrophone(ctx, saved, listed.devices)
	}
	return replaceView(ctx, microphoneOrderView(saved, listed)), nil
}

// microphoneOrderView is the microphones by priority, a list the user reorders. Once they are listed, the row of the
// one the next dictation records from says so, a disconnected one says it is not connected and can be forgotten, and
// the system microphone names the device it stands for.
func microphoneOrderView(saved []savedMicrophone, listed microphoneList) api.View {
	next := nextMicrophone(saved, listed.devices)
	items := make([]api.Item, 0, len(saved))
	for rank, mic := range saved {
		item := microphoneItem(mic, listed, mic.ID == next.ID)
		item.Glyph, item.TileGlyph = strconv.Itoa(rank+1), true
		items = append(items, item)
	}
	view := api.ListView(microphonesTitle, items...)
	view.Placeholder = "Search Microphones"
	view.OnReorder = &api.ActionRef{ID: refReorderMicrophones}
	view.Refresh = &api.Refresh{Immediate: true, Ref: &api.ActionRef{ID: refListMicrophoneOrder}}
	return view
}

func microphoneItem(mic savedMicrophone, listed microphoneList, next bool) api.Item {
	item := api.Item{ID: mic.ID, Title: mic.Title, Icon: "mic"}
	if isDefaultDevice(mic.ID) {
		item.Title, item.Subtitle = systemDefaultTitle, systemDefaultSubtitle
		if title := deviceTitle(listed.devices, defaultDeviceID); title != "" {
			item.Subtitle += " · " + title
		}
	}
	if !listed.known {
		return item
	}
	switch {
	case next:
		item.Accessories = []api.Accessory{{Text: willUseAccessory}}
	case !connected(listed.devices, mic.ID):
		item.Accessories = []api.Accessory{{Text: notConnectedAccessory}}
		item.Actions = []api.Action{api.Run(refForgetMicrophone, "Forget Microphone", map[string]string{argID: mic.ID})}
	}
	return item
}
