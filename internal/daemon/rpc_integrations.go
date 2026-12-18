package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"hyla/internal/plugins/manifest"
	"hyla/internal/plugins/rpc"
	"hyla/internal/proto"
	"hyla/internal/settings"
)

func (d *Daemon) callIntegrations(method string, raw json.RawMessage) (any, error, bool) {
	switch method {
	case "feishu.message", "feishu.keep", "feishu.kept", "feishu.take":
		res, err := d.feishuShared(method, raw)
		return res, err, true

	case "conversations":
		return d.conversations(), nil, true

	case "update.check":
		// Ask the app to check its update feed now: the answer is the
		// version it found, staged when it downloaded it, or an error. A
		// check takes a moment, so the app answers over the connection it
		// has; no app means no updater to ask.
		res, err := d.updateCheck()
		return res, err, true

	case "update.answer":
		var p proto.UpdateAnswerParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		return d.updateAnswer(p.UpdateCheck, p.Req), nil, true

	case "feishu.status":
		return d.feishuStatus(), nil, true

	case "feishu.chats", "feishu.feed", "feishu.send":
		res, err := d.feishuWindow(method, raw)
		return res, err, true

	case "feishu.restart":
		var p proto.FeishuEnv
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if len(p.Env) > 0 {
			if err := settings.SetAppEnv(p.Host, p.Env, time.Now()); err != nil {
				return nil, err, true
			}
		}
		d.startFeishu()
		d.mu.Lock()
		d.idleAt = time.Now()
		d.mu.Unlock()
		return true, nil, true

	case "conversation.resume":
		var p proto.ConversationParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.resumeConversation(p)
		return res, err, true

	case "conversation.forget":
		var p proto.ConversationParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if !d.convs.forget(p.Agent, p.ID) {
			return nil, fmt.Errorf("no conversation %s of %s", p.ID, p.Agent), true
		}
		d.changed()
		return true, nil, true

	case "conversation.archive":
		var p proto.ConversationParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if !d.convs.archive(p.Agent, p.ID, p.Archived) {
			return nil, fmt.Errorf("no conversation %s of %s", p.ID, p.Agent), true
		}
		d.changed()
		return true, nil, true

	case "conversation.unarchive":
		var p proto.ConversationParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if !d.convs.archive(p.Agent, p.ID, false) {
			return nil, fmt.Errorf("no conversation %s of %s", p.ID, p.Agent), true
		}
		d.changed()
		return true, nil, true

	case "ended":
		d.mu.Lock()
		defer d.mu.Unlock()
		return slices.Clone(d.ended), nil, true

	case "ended.resume", "ended.archive", "ended.unarchive", "ended.delete":
		var p proto.IDParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.endedCall(method, p.ID)
		return res, err, true

	case "plugin.list":
		return d.pluginList(), nil, true

	case "plugin.call":
		var p rpc.PluginCallParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		res, err := d.pluginCall(p)
		return res, err, true

	case "plugin.reload":
		snap, err := manifest.ApplyBase(d.pluginStore())
		if err != nil {
			return nil, err, true
		}
		if d.plugins != nil {
			if err := d.plugins.ReloadWithPlugins(snap.Plugins); err != nil {
				return nil, err, true
			}
			d.plugins.NotifyTopic("settings.changed", nil)
		}
		d.mu.Lock()
		d.broadcastLocked(proto.Message{Event: "plugin.reload"})
		d.mu.Unlock()
		d.changed()
		return true, nil, true

	case "plugin.restart":
		var p rpc.PluginControlParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if d.plugins == nil {
			return nil, errors.New("plugin host not initialized"), true
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := d.plugins.Restart(ctx, p.PluginID); err != nil {
			return nil, err, true
		}
		d.mu.Lock()
		d.broadcastLocked(proto.Message{Event: "plugin.reload", Plugin: p.PluginID})
		d.mu.Unlock()
		d.changed()
		return true, nil, true

	case "plugin.logs":
		var p rpc.PluginLogsParams
		if err := rpcDecode(raw, &p); err != nil {
			return nil, err, true
		}
		if d.plugins == nil {
			path, err := d.pluginStore().LogPath(p.PluginID)
			if err != nil {
				return nil, err, true
			}
			return rpc.PluginLogsResult{Path: path}, nil, true
		}
		res, err := d.plugins.Logs(p.PluginID, p.Lines)
		return res, err, true
	}
	return nil, nil, false
}
