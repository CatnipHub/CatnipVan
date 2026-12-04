package wechat

import (
	"encoding/xml"
	"fmt"
	"time"

	"github.com/Van-Zone/CatnipVan/internal/message"
)

type wechatXML struct {
	XMLName      xml.Name `xml:"xml"`
	ToUserName   string   `xml:"ToUserName"`
	FromUserName string   `xml:"FromUserName"`
	CreateTime   string   `xml:"CreateTime"`
	MsgType      string   `xml:"MsgType"`
	Content      string   `xml:"Content"`
	MsgID        string   `xml:"MsgId"`
	Event        string   `xml:"Event"`
}

func convertWechatXML(body []byte, a *Adapter) {
	var x wechatXML
	if err := xml.Unmarshal(body, &x); err != nil {
		return
	}
	if x.MsgType != "text" && x.MsgType != "event" {
		return
	}
	ev := &message.Event{
		UserID:  x.FromUserName,
		Message: message.Chain{message.Text(x.Content)},
		Raw:     map[string]any{"xml": string(body), "msg_type": x.MsgType, "event": x.Event},
	}
	if x.MsgType == "event" {
		ev.PostType = message.PostNotice
		ev.Message = message.Chain{message.Text(x.Event)}
	} else {
		ev.PostType = message.PostPrivateMessage
		ev.MessageType = "private"
		ev.MessageID = x.MsgID
	}
	a.SetSelfID(x.ToUserName)
	a.EmitEvent(ev.PostType, ev, a.ComputeCapabilities(ev))
}

func buildPassiveReplyXML(toUser, fromUser, content string) string {
	return fmt.Sprintf(
		`<xml><ToUserName><![CDATA[%s]]></ToUserName><FromUserName><![CDATA[%s]]></FromUserName><CreateTime>%d</CreateTime><MsgType><![CDATA[text]]></MsgType><Content><![CDATA[%s]]></Content></xml>`,
		toUser, fromUser, messageNow(), content,
	)
}

func messageNow() int64 {
	return time.Now().Unix()
}

func parseWechatFromUser(body []byte) string {
	var x wechatXML
	if err := xml.Unmarshal(body, &x); err != nil {
		return ""
	}
	return x.FromUserName
}
