package qq

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/adapter/chainutil"
	"github.com/Van-Zone/CatnipVan/internal/message"
)

const (
	msgCacheMax = 1000
	msgCacheTTL = time.Hour
	streamTTL   = 5 * time.Minute
)

type cachedMsg struct {
	ev       *message.Event
	expireAt time.Time
}

type streamSession struct {
	streamMsgID string
	index       int
	msgID       string
	eventID     string
	expireAt    time.Time
}

func (a *Adapter) dispatchCallAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "send_group_msg":
		return a.sendByAPI(ctx, "group", paramStr(params, "group_id"), params)
	case "send_private_msg":
		return a.sendByAPI(ctx, "c2c", paramStr(params, "user_id"), params)
	case "send_msg":
		if gid := paramStr(params, "group_id"); gid != "" {
			return a.sendByAPI(ctx, "group", gid, params)
		}
		return a.sendByAPI(ctx, "c2c", paramStr(params, "user_id"), params)
	case "send_channel_msg", "send_guild_msg":
		return a.sendByAPI(ctx, "channel", paramStr(params, "channel_id"), params)
	case "send_dms_msg", "send_direct_msg":
		return a.sendByAPI(ctx, "dms", paramStr(params, "guild_id"), params)

	case "delete_msg", "recall_msg":
		return a.recallMessage(ctx, params)
	case "recall_group_msg":
		gid, mid := paramStr(params, "group_id"), paramStr(params, "message_id")
		return a.openapi(ctx, http.MethodDelete, "/v2/groups/"+encPath(gid)+"/messages/"+encPath(mid), nil)
	case "recall_private_msg", "recall_c2c_msg":
		uid, mid := paramStr(params, "user_id"), paramStr(params, "message_id")
		return a.openapi(ctx, http.MethodDelete, "/v2/users/"+encPath(uid)+"/messages/"+encPath(mid), nil)
	case "recall_channel_msg", "delete_channel_msg":
		cid, mid := paramStr(params, "channel_id"), paramStr(params, "message_id")
		q := map[string]any{"hidetip": params["hidetip"]}
		return a.openapiCall(ctx, http.MethodDelete, "/channels/"+encPath(cid)+"/messages/"+encPath(mid), nil, q)
	case "recall_dms_msg", "delete_dms_msg":
		gid, mid := paramStr(params, "guild_id"), paramStr(params, "message_id")
		q := map[string]any{"hidetip": params["hidetip"]}
		return a.openapiCall(ctx, http.MethodDelete, "/dms/"+encPath(gid)+"/messages/"+encPath(mid), nil, q)

	case "get_msg":
		mid := paramStr(params, "message_id", "messageId")
		if mid == "" {
			return nil, fmt.Errorf("qq: get_msg missing message_id")
		}
		if ev := a.getCachedMessage(mid); ev != nil {
			return ev, nil
		}
		if cid := paramStr(params, "channel_id"); cid != "" {
			return a.openapi(ctx, http.MethodGet, "/channels/"+encPath(cid)+"/messages/"+encPath(mid), nil)
		}
		return nil, fmt.Errorf("qq: message %s not in cache (group/c2c have no fetch API)", mid)

	case "upload_group_media", "upload_group_file":
		return a.uploadMediaAPI(ctx, "group", paramStr(params, "group_id"), uploadSourceFromParams(params), "file", params)
	case "upload_private_media", "upload_private_file", "upload_c2c_media":
		return a.uploadMediaAPI(ctx, "c2c", paramStr(params, "user_id"), uploadSourceFromParams(params), "file", params)

	case "get_group_member_list":
		return a.openapiCall(ctx, http.MethodGet, "/v2/groups/"+encPath(paramStr(params, "group_id"))+"/members", nil, map[string]any{"cursor": params["cursor"]})
	case "get_group_member_info":
		gid := paramStr(params, "group_id")
		member := paramStr(params, "member_openid", "member_id", "user_id")
		return a.openapi(ctx, http.MethodGet, "/v2/groups/"+encPath(gid)+"/members/"+encPath(member), nil)
	case "get_group_bot_info", "get_group_bot_self_info", "get_group_bot_state":
		return a.openapi(ctx, http.MethodGet, "/v2/groups/"+encPath(paramStr(params, "group_id"))+"/bot_state", nil)
	case "get_group_info":
		return a.openapi(ctx, http.MethodGet, "/v2/groups/"+encPath(paramStr(params, "group_id"))+"/info", nil)

	case "set_group_ban", "set_group_mute":
		return a.setGroupMute(ctx, params, muteOpAdd())
	case "update_group_ban", "update_group_mute":
		return a.setGroupMute(ctx, params, muteOpUpdate())
	case "unset_group_ban", "unset_group_mute", "delete_group_ban":
		return a.setGroupMute(ctx, params, muteOpDel())
	case "get_group_ban_setting", "get_group_mute_setting", "get_restrict_chat_setting":
		return a.openapi(ctx, http.MethodGet, "/v2/groups/"+encPath(paramStr(params, "group_id"))+"/restrict_chat_setting", nil)

	case "set_group_kick", "set_group_kick_member", "batch_remove_members":
		ids := pickMemberIds(params)
		if len(ids) == 0 {
			return nil, fmt.Errorf("qq: kick missing member_openid(s)")
		}
		body := map[string]any{
			"member_openids":            ids,
			"add_to_member_blacklist": params["add_to_member_blacklist"],
		}
		if body["add_to_member_blacklist"] == nil {
			body["add_to_member_blacklist"] = params["blacklist"]
		}
		return a.openapi(ctx, http.MethodPost, "/v2/groups/"+encPath(paramStr(params, "group_id"))+"/batch_remove_members", body)

	case "get_group_blacklist":
		return a.openapiCall(ctx, http.MethodGet, "/v2/groups/"+encPath(paramStr(params, "group_id"))+"/member_blacklist", nil, map[string]any{
			"cursor": params["cursor"], "limit": params["limit"],
		})
	case "set_group_blacklist", "add_group_blacklist":
		return a.openapi(ctx, http.MethodPost, "/v2/groups/"+encPath(paramStr(params, "group_id"))+"/member_blacklist", map[string]any{
			"op": muteOpAdd(), "member_openids": pickMemberIds(params),
		})
	case "unset_group_blacklist", "delete_group_blacklist":
		return a.openapi(ctx, http.MethodPost, "/v2/groups/"+encPath(paramStr(params, "group_id"))+"/member_blacklist", map[string]any{
			"op": muteOpDel(), "member_openids": pickMemberIds(params),
		})

	case "get_join_request_list", "join_request_list":
		gid := paramStr(params, "group_id", "group_openid")
		if gid == "" {
			return nil, fmt.Errorf("qq: get_join_request_list missing group_id")
		}
		return a.openapiCall(ctx, http.MethodGet, "/v2/groups/"+encPath(gid)+"/join_request_list", nil, map[string]any{
			"cursor": params["cursor"], "limit": params["limit"],
		})
	case "approval_join_request", "approve_join_request", "handle_join_request":
		gid := paramStr(params, "group_id", "group_openid")
		member := paramStr(params, "member_openid", "user_openid", "user_id")
		if gid == "" || member == "" {
			return nil, fmt.Errorf("qq: approval needs group and member openid")
		}
		op := strings.ToLower(paramStr(params, "op"))
		if op == "" {
			if params["approve"] == false {
				op = "decline"
			} else {
				op = "approve"
			}
		}
		body := map[string]any{"op": op}
		if jid := paramStr(params, "join_request_id"); jid != "" {
			body["join_request_id"] = jid
		}
		if op == "decline" {
			if r := paramStr(params, "reject_reason", "reason"); r != "" {
				body["reject_reason"] = r
			}
		}
		return a.openapi(ctx, http.MethodPost, "/v2/groups/"+encPath(gid)+"/approval_join_request/"+encPath(member), body)

	case "get_menu":
		return a.openapi(ctx, http.MethodGet, "/v2/menu", nil)
	case "set_menu", "update_menu", "put_menu":
		menu, _ := params["menu"].(map[string]any)
		if menu == nil {
			if items, ok := params["items"].([]any); ok {
				menu = map[string]any{"items": items}
			}
		}
		if menu == nil {
			return nil, fmt.Errorf("qq: set_menu needs menu.items")
		}
		return a.openapi(ctx, http.MethodPut, "/v2/menu", map[string]any{"menu": menu})

	case "generate_url_link", "get_share_url", "create_share_url":
		body := map[string]any{}
		if params["callback_data"] != nil {
			body["callback_data"] = fmt.Sprint(params["callback_data"])
		}
		return a.openapi(ctx, http.MethodPost, "/v2/generate_url_link", body)

	case "reply_interaction", "interaction_reply", "reply_action":
		return a.ackInteraction(ctx, paramStr(params, "interaction_id", "action_id", "id"), params)

	case "get_self_info", "get_me":
		return a.openapi(ctx, http.MethodGet, "/users/@me", nil)

	case "stream_send_message", "send_stream_msg", "stream_message":
		return a.streamSend(ctx, params)
	}

	// Guild / channel passthrough (HTTP proxy to official API paths)
	if v, err := a.dispatchGuildAPI(ctx, action, params); v != nil || err != nil {
		return v, err
	}

	return nil, fmt.Errorf("qq unsupported api: %s", action)
}

func (a *Adapter) sendByAPI(ctx context.Context, targetType, openid string, params map[string]any) (any, error) {
	if openid == "" {
		return nil, fmt.Errorf("qq: missing target openid")
	}
	chain := chainutil.ParamsChain(params)
	text := segmentsToQqText(chain)
	md := extractMarkdown(chain)
	body := map[string]any{"msg_seq": a.nextMsgSeq(targetType + ":" + openid)}
	if mid := paramStr(params, "msg_id"); mid != "" {
		body["msg_id"] = mid
	}
	if eid := paramStr(params, "event_id"); eid != "" {
		body["event_id"] = eid
	}
	var path string
	switch targetType {
	case "group":
		path = "/v2/groups/" + encPath(openid) + "/messages"
	case "c2c":
		path = "/v2/users/" + encPath(openid) + "/messages"
	case "channel":
		path = "/channels/" + encPath(openid) + "/messages"
	case "dms":
		path = "/dms/" + encPath(openid) + "/messages"
	default:
		return nil, fmt.Errorf("qq: unknown target %s", targetType)
	}
	mediaSeg := findMediaSeg(chain)
	if targetType == "group" || targetType == "c2c" {
		if md != "" {
			body["content"] = ""
			body["msg_type"] = 2
			body["markdown"] = map[string]any{"content": md}
		} else if mediaSeg != nil {
			src := mediaSource(mediaSeg)
			if src == "" {
				return nil, fmt.Errorf("qq: media segment missing url/file")
			}
			fileInfo, err := a.uploadMedia(ctx, targetType, openid, src, mediaSeg.Type, nil)
			if err != nil {
				return nil, err
			}
			body["msg_type"] = 7
			body["media"] = map[string]any{"file_info": fileInfo}
			body["content"] = text
			if body["content"] == "" {
				body["content"] = mediaPlaceholder(mediaSeg.Type)
			}
		} else {
			body["content"] = text
			body["msg_type"] = 0
		}
	} else {
		if md != "" {
			body["markdown"] = map[string]any{"content": md}
		} else if text != "" {
			body["content"] = text
		}
	}
	var out map[string]any
	var err error
	if targetType == "channel" && mediaSeg != nil && mediaSeg.Type == "image" && md == "" {
		src := mediaSource(mediaSeg)
		var imgData []byte
		var imgName string
		if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
			dl, dlErr := a.downloadRemoteMedia(ctx, src)
			if dlErr == nil {
				imgData, _ = os.ReadFile(dl.path)
				imgName = dl.fileName
				defer os.Remove(dl.path)
			} else {
				body["image"] = src
			}
		} else if src != "" {
			if st, stErr := os.Stat(src); stErr == nil && !st.IsDir() {
				imgData, _ = os.ReadFile(src)
				imgName = filepath.Base(src)
			}
		}
		if len(imgData) > 0 {
			fields := map[string]string{}
			for k, v := range body {
				if v == nil {
					continue
				}
				switch tv := v.(type) {
				case string:
					fields[k] = tv
				default:
					b, _ := json.Marshal(tv)
					fields[k] = string(b)
				}
			}
			if imgName == "" {
				imgName = "image.png"
			}
			out, err = a.openapiMultipart(ctx, http.MethodPost, path, fields, "file_image", imgName, imgData)
		} else {
			out, err = a.openapi(ctx, http.MethodPost, path, body)
		}
	} else {
		if targetType == "channel" && mediaSeg != nil && mediaSeg.Type != "image" {
			return nil, fmt.Errorf("qq: channel send unsupported media type %s", mediaSeg.Type)
		}
		out, err = a.openapi(ctx, http.MethodPost, path, body)
	}
	if err != nil {
		return nil, err
	}
	sentID := fmt.Sprint(out["id"])
	a.cacheSentMessage(targetType, openid, chain, sentID)
	a.IncSent()
	return map[string]any{"id": sentID, "message_id": sentID}, nil
}

func extractMarkdown(segs message.Chain) string {
	for _, s := range segs {
		if s.Type == "markdown" {
			if c, ok := s.Data["content"].(string); ok {
				return c
			}
			if t, ok := s.Data["text"].(string); ok {
				return t
			}
		}
	}
	return ""
}

func (a *Adapter) recallMessage(ctx context.Context, params map[string]any) (any, error) {
	if gid := paramStr(params, "group_id"); gid != "" {
		params["group_id"] = gid
		return a.dispatchCallAPI(ctx, "recall_group_msg", params)
	}
	if uid := paramStr(params, "user_id"); uid != "" {
		return a.dispatchCallAPI(ctx, "recall_private_msg", params)
	}
	if cid := paramStr(params, "channel_id"); cid != "" {
		return a.dispatchCallAPI(ctx, "recall_channel_msg", params)
	}
	return nil, fmt.Errorf("qq: recall needs group_id, user_id, or channel_id")
}

func (a *Adapter) ackInteraction(ctx context.Context, id string, params map[string]any) (any, error) {
	if id == "" {
		return nil, fmt.Errorf("qq: interaction id required")
	}
	a.interMu.Lock()
	if a.ackedInteractions == nil {
		a.ackedInteractions = make(map[string]struct{})
	}
	if _, ok := a.ackedInteractions[id]; ok {
		a.interMu.Unlock()
		return map[string]any{"ok": true}, nil
	}
	a.ackedInteractions[id] = struct{}{}
	a.interMu.Unlock()
	code := 0
	if v, ok := params["code"].(float64); ok {
		code = int(v)
	}
	_, err := a.openapi(ctx, http.MethodPut, "/interactions/"+encPath(id), map[string]any{"code": code})
	return map[string]any{"ok": true}, err
}

func (a *Adapter) streamSend(ctx context.Context, params map[string]any) (any, error) {
	uid := paramStr(params, "user_openid", "user_id")
	if uid == "" {
		return nil, fmt.Errorf("qq: stream message missing user_openid")
	}
	body := map[string]any{}
	for _, key := range []string{
		"input_mode", "input_state", "index", "content_type", "content_raw",
		"event_id", "msg_id", "stream_msg_id", "msg_seq", "is_wakeup", "content",
	} {
		if params[key] != nil {
			body[key] = params[key]
		}
	}
	if body["content_raw"] == nil && params["content"] != nil {
		body["content_raw"] = fmt.Sprint(params["content"])
	}
	a.streamMu.Lock()
	prev := a.streamSessions[uid]
	alive := prev != nil && prev.expireAt.After(time.Now())
	final := params["final"] == true
	if v, ok := params["input_state"].(float64); ok && int(v) == 10 {
		final = true
	}
	if body["index"] == nil {
		if alive {
			body["index"] = prev.index + 1
		} else {
			body["index"] = 0
		}
	}
	if body["stream_msg_id"] == nil && alive {
		body["stream_msg_id"] = prev.streamMsgID
	}
	if body["content_type"] == nil {
		body["content_type"] = "markdown"
	}
	if body["input_mode"] == nil {
		body["input_mode"] = "append"
	}
	if body["input_state"] == nil {
		if final {
			body["input_state"] = 10
		} else {
			body["input_state"] = 1
		}
	}
	a.streamMu.Unlock()

	out, err := a.openapi(ctx, http.MethodPost, "/v2/users/"+encPath(uid)+"/stream_messages", body)
	if err != nil {
		return nil, err
	}
	streamID := paramStr(body, "stream_msg_id")
	if streamID == "" {
		streamID = fmt.Sprint(out["id"])
	}
	a.streamMu.Lock()
	if final {
		delete(a.streamSessions, uid)
	} else if streamID != "" {
		idx := 0
		if v, ok := body["index"].(int); ok {
			idx = v
		} else if v, ok := body["index"].(float64); ok {
			idx = int(v)
		}
		a.streamSessions[uid] = &streamSession{
			streamMsgID: streamID,
			index:       idx,
			msgID:       paramStr(body, "msg_id"),
			eventID:     paramStr(body, "event_id"),
			expireAt:    time.Now().Add(streamTTL),
		}
	}
	a.streamMu.Unlock()
	return map[string]any{"stream_msg_id": streamID, "index": body["index"], "id": out["id"]}, nil
}

func (a *Adapter) cacheSentMessage(targetType, openid string, segs message.Chain, msgID string) {
	if msgID == "" {
		return
	}
	isPrivate := targetType == "c2c"
	ev := &message.Event{
		BotID:     a.BotID(),
		SelfID:    a.SelfID(),
		Message:   segs,
		MessageID: msgID,
		Platform:  a.Platform(),
		Raw: map[string]any{
			"message_id": msgID,
			"platform":   "qq-official",
		},
	}
	if isPrivate {
		ev.UserID = openid
		ev.PostType = message.PostPrivateMessage
		ev.MessageType = "private"
	} else {
		ev.GroupID = openid
		ev.PostType = message.PostGroupMessage
		ev.MessageType = "group"
	}
	a.cacheMessage(msgID, ev)
}

func (a *Adapter) cacheMessage(msgID string, ev *message.Event) {
	a.msgCacheMu.Lock()
	defer a.msgCacheMu.Unlock()
	if a.msgCache == nil {
		a.msgCache = make(map[string]cachedMsg)
	}
	if len(a.msgCache) >= msgCacheMax {
		for k, v := range a.msgCache {
			if v.expireAt.Before(time.Now()) {
				delete(a.msgCache, k)
			}
		}
	}
	a.msgCache[msgID] = cachedMsg{ev: ev, expireAt: time.Now().Add(msgCacheTTL)}
}

func (a *Adapter) getCachedMessage(msgID string) *message.Event {
	a.msgCacheMu.RLock()
	defer a.msgCacheMu.RUnlock()
	if c, ok := a.msgCache[msgID]; ok && c.expireAt.After(time.Now()) {
		return c.ev
	}
	return nil
}

// dispatchGuildAPI maps remaining channel/guild actions (subset matching TS adapter).
func (a *Adapter) dispatchGuildAPI(ctx context.Context, action string, params map[string]any) (any, error) {
	switch action {
	case "get_guild_list", "get_guilds":
		return a.openapiCall(ctx, http.MethodGet, "/users/@me/guilds", nil, map[string]any{
			"before": params["before"], "after": params["after"], "limit": params["limit"],
		})
	case "get_guild":
		return a.openapi(ctx, http.MethodGet, "/guilds/"+encPath(paramStr(params, "guild_id")), nil)
	case "get_channels", "get_channel_list":
		return a.openapi(ctx, http.MethodGet, "/guilds/"+encPath(paramStr(params, "guild_id"))+"/channels", nil)
	case "get_channel":
		return a.openapi(ctx, http.MethodGet, "/channels/"+encPath(paramStr(params, "channel_id")), nil)
	case "create_dms", "create_direct_session":
		return a.openapi(ctx, http.MethodPost, "/users/@me/dms", map[string]any{
			"recipient_id":     paramStr(params, "recipient_id", "user_id"),
			"source_guild_id":  paramStr(params, "source_guild_id", "guild_id"),
		})
	case "create_channel":
		return a.openapi(ctx, http.MethodPost, "/guilds/"+encPath(paramStr(params, "guild_id"))+"/channels", params)
	case "delete_channel":
		return a.openapi(ctx, http.MethodDelete, "/channels/"+encPath(paramStr(params, "channel_id")), nil)
	}
	return nil, nil
}