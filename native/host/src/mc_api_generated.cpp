// Generated from ApiTable.g.cs
#include "abi.h"
#include "mc_api.h"
#include "ipc.h"
#include "util.h"
#include <nlohmann/json.hpp>
#include <string>
using json = nlohmann::json;
namespace mcapi {

static intptr_t __stdcall mc_d3746b4fc90b(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  ipc::emit_log(util::ansi_to_utf8(p0));
  return util::ret_ansi("1");
}

static intptr_t __stdcall mc_bc1cdb0fe5ab(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  if (util::mute_send()) return util::ret_ansi("1");
  return util::ret_ansi(ipc::emit_send_private(p0, p1) ? "1" : "0");
}

static intptr_t __stdcall mc_3a97abfcec6f(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  params["2"] = (int64_t)p2;
  if (util::mute_send()) return util::ret_ansi("1");
  return util::ret_ansi(ipc::emit_send_group(p0, p1, p2) ? "1" : "0");
}

static intptr_t __stdcall mc_5e8211fcded2(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  if (util::mute_send()) return util::ret_ansi("1");
  return util::ret_ansi(ipc::emit_send_private(p0, p1) ? "1" : "0");
}

static intptr_t __stdcall mc_6db9782351a3(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  params["2"] = (int64_t)p2;
  if (util::mute_send()) return util::ret_ansi("1");
  return util::ret_ansi(ipc::emit_send_group(p0, p1, p2) ? "1" : "0");
}

static int32_t __stdcall mc_6101609624c0(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  if (util::mute_send()) return 1;
  return ipc::emit_send_temp(p0, p1, p2) ? 1 : 0;
}

static intptr_t __stdcall mc_026b1668883f(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  auto r = ipc::api_call("发送咨询消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_e49d6cddb96f(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  auto r = ipc::api_call("添加好友", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_dfba10915953(intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  auto r = ipc::api_call("添加群", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_5a35d2b659bb(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  auto r = ipc::api_call("删除好友", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_c924ce65b0dc(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  auto r = ipc::api_call("发送好友json消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_d52d639300c4(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  auto r = ipc::api_call("发送群json消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_9ba6d067c74f(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  auto r = ipc::api_call("取昵称", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi(std::string("用户") + (p0 ? p0 : ""));
}

static intptr_t __stdcall mc_bfd7c16718be(void) {
  json params = json::object();
  return util::ret_ansi(util::bot_nick());
}

static intptr_t __stdcall mc_a4652423a049(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  auto r = ipc::api_call("取群名称", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi(std::string("群") + (p0 ? p0 : ""));
}

static intptr_t __stdcall mc_1858c77087b5(void) {
  json params = json::object();
  auto r = ipc::api_call("获取skey", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static void __stdcall mc_30ad3da3aebb(intptr_t) {
  json params = json::object();
  (void)p0;
  ipc::api_call("获取pskey", params);
}

static intptr_t __stdcall mc_8f2f15d45e8a(void) {
  json params = json::object();
  auto r = ipc::api_call("获取clientkey", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_2d96d27d9682(void) {
  json params = json::object();
  return util::ret_ansi(util::bot_qq());
}

static int32_t __stdcall mc_ccaa7c20fec3(intptr_t) {
  json params = json::object();
  (void)p0;
  auto r = ipc::api_call("取好友列表", params);
  if (r.ok && !r.str_val.empty() && p1) { *p1 = util::ret_ansi(r.str_val); return 1; }
  if (p1) *p1 = util::ret_ansi("");
  return 0;
}

static int32_t __stdcall mc_7d61b09709a7(intptr_t) {
  json params = json::object();
  (void)p0;
  auto r = ipc::api_call("取群列表", params);
  if (r.ok && !r.str_val.empty() && p1) { *p1 = util::ret_ansi(r.str_val); return 1; }
  if (p1) *p1 = util::ret_ansi("");
  return 0;
}

static int32_t __stdcall mc_1ccecddfdccc(intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  (void)p1;
  auto r = ipc::api_call("取群成员列表", params);
  if (r.ok && !r.str_val.empty() && p1) { *p1 = util::ret_ansi(r.str_val); return 1; }
  if (p1) *p1 = util::ret_ansi("");
  return 0;
}

static intptr_t __stdcall mc_cdf52e634949(intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  if (p3) params["3"] = util::ansi_to_utf8(p3);
  (void)p4;
  if (p5) params["5"] = util::ansi_to_utf8(p5);
  auto r = ipc::api_call("取群成员名片", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static bool __stdcall mc_261e929d2984(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  (void)p1;
  auto r = ipc::api_call("取群简略信息", params);
  return r.ok && r.bool_val;
}

static intptr_t __stdcall mc_4e65c9d7e301(intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  auto r = ipc::api_call("取管理层列表", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static bool __stdcall mc_b490ea85b529(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = p2;
  auto r = ipc::api_call("删除群成员", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_e99ed4c8fcc1(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = (int32_t)p2;
  auto r = ipc::api_call("禁言群成员", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_d908af8bf93d(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int32_t)p1;
  auto r = ipc::api_call("全群禁言", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_41658d415cc3(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  auto r = ipc::api_call("退群", params);
  return r.ok && r.bool_val;
}

static int64_t __stdcall mc_1cfd4271fb1f(intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  auto r = ipc::api_call("是否被禁言", params);
  return r.ok ? r.int64_val : 0;
}

static void __stdcall mc_83cc67f331d6(intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = (int64_t)p2;
  params["3"] = (int32_t)p3;
  params["4"] = (int32_t)p4;
  if (p5) params["5"] = util::ansi_to_utf8(p5);
  ipc::api_call("处理群验证事件", params);
}

static void __stdcall mc_ec38b3a2fe88(intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = (int64_t)p2;
  params["3"] = (int32_t)p3;
  params["4"] = (int32_t)p4;
  if (p5) params["5"] = util::ansi_to_utf8(p5);
  ipc::api_call("处理好友验证事件", params);
}

static void __stdcall mc_e49932cd5ff5(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  ipc::api_call("QQ点赞", params);
}

static bool __stdcall mc_3da66e66e458(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  (void)p1;
  auto r = ipc::api_call("查询好友信息", params);
  return r.ok && r.bool_val;
}

static intptr_t __stdcall mc_3d1d260dbd68(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  auto r = ipc::api_call("发送好友xml消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_857d30f501a6(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  auto r = ipc::api_call("发送群xml消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_93ecd3fe3ddd(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  params["2"] = (int32_t)p2;
  auto r = ipc::api_call("语音转文本", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static void __stdcall mc_aa287fba1705(intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  (void)p1;
  ipc::api_call("文本转语音", params);
}

static intptr_t __stdcall mc_a56c8c8c63e0(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  auto r = ipc::api_call("取语音下载地址", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static void __stdcall mc_1862f804e004(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int32_t)p0;
  params["1"] = (int32_t)p1;
  params["2"] = (int32_t)p2;
  ipc::api_call("设置在线状态", params);
}

static void __stdcall mc_7dacdb6ec2af(intptr_t) {
  json params = json::object();
  params["0"] = (intptr_t)p0;
  ipc::api_call("推送群消息", params);
}

static void __stdcall mc_9e9b765af15c(intptr_t) {
  json params = json::object();
  params["0"] = (intptr_t)p0;
  ipc::api_call("推送私聊消息", params);
}

static void __stdcall mc_76c6559490dc(intptr_t) {
  json params = json::object();
  params["0"] = (intptr_t)p0;
  ipc::api_call("推送事件消息", params);
}

static bool __stdcall mc_4fab4a1301e3(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  auto r = ipc::api_call("是否开通QQ咨", params);
  return r.ok && r.bool_val;
}

static intptr_t __stdcall mc_5a30814a699d(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = (int64_t)p2;
  auto r = ipc::api_call("撤回群聊消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_5853f1e454b0(intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = (int64_t)p2;
  params["3"] = (int64_t)p3;
  auto r = ipc::api_call("撤回私聊消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_728d887af076(intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int32_t)p0;
  params["1"] = (int64_t)p1;
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  if (p3) params["3"] = util::ansi_to_utf8(p3);
  if (p4) params["4"] = util::ansi_to_utf8(p4);
  if (p5) params["5"] = util::ansi_to_utf8(p5);
  if (p6) params["6"] = util::ansi_to_utf8(p6);
  if (p7) params["7"] = util::ansi_to_utf8(p7);
  auto r = ipc::api_call("分享音乐", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static void __stdcall mc_a7df7cf0350f(intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  ipc::api_call("打好友电话", params);
}

static void __stdcall mc_cd68bd6bc24a(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  ipc::api_call("拒绝好友电话", params);
}

static void __stdcall mc_9df2df8375e8(intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  params["1"] = (int32_t)p1;
  params["2"] = (int64_t)p2;
  if (p3) params["3"] = util::ansi_to_utf8(p3);
  ipc::api_call("接受好友电话", params);
}

static int32_t __stdcall mc_9c9c6ca7ad96(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  auto r = ipc::api_call("置群成员专属头衔", params);
  return r.ok ? r.int_val : 0;
}

static bool __stdcall mc_8637d3b1ce20(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  auto r = ipc::api_call("置签名", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_8ba7b7aa18f6(intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  params["1"] = (int32_t)p1;
  params["2"] = (int32_t)p2;
  params["3"] = (int32_t)p3;
  params["4"] = (int32_t)p4;
  params["5"] = (int32_t)p5;
  if (p6) params["6"] = util::ansi_to_utf8(p6);
  if (p7) params["7"] = util::ansi_to_utf8(p7);
  if (p8) params["8"] = util::ansi_to_utf8(p8);
  if (p9) params["9"] = util::ansi_to_utf8(p9);
  if (p10) params["10"] = util::ansi_to_utf8(p10);
  if (p11) params["11"] = util::ansi_to_utf8(p11);
  if (p12) params["12"] = util::ansi_to_utf8(p12);
  if (p13) params["13"] = util::ansi_to_utf8(p13);
  auto r = ipc::api_call("修改资料", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_6c53459aa10b(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  auto r = ipc::api_call("戳一戳", params);
  return r.ok && r.bool_val;
}

static int32_t __stdcall mc_2e36e97164dd(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  auto r = ipc::api_call("设置群昵称", params);
  return r.ok ? r.int_val : 0;
}

static intptr_t __stdcall mc_e75092af786b(intptr_t) {
  json params = json::object();
  params["0"] = (intptr_t)p0;
  auto r = ipc::api_call("合并转发消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static bool __stdcall mc_5e0de071be8e(intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (intptr_t)p0;
  params["1"] = (double)p1;
  params["2"] = (int32_t)p2;
  params["3"] = (int32_t)p3;
  if (p4) params["4"] = util::ansi_to_utf8(p4);
  if (p5) params["5"] = util::ansi_to_utf8(p5);
  auto r = ipc::api_call("上传涂鸦", params);
  return r.ok && r.bool_val;
}

static intptr_t __stdcall mc_6bd844d37158(intptr_t, const uint8_t* data1, int32_t len1, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["bytes"] = util::bytes_b64(data1, len1);
  params["2"] = (int32_t)p1;
  auto r = ipc::api_call("上传群图片", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_3400b8b4b156(intptr_t, const uint8_t* data1, int32_t len1, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["bytes"] = util::bytes_b64(data1, len1);
  params["2"] = (int32_t)p1;
  auto r = ipc::api_call("上传好友图片", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static int32_t __stdcall mc_131f1c3ca3c6(const uint8_t* data0, int32_t len0, intptr_t) {
  json params = json::object();
  params["bytes"] = util::bytes_b64(data0, len0);
  params["1"] = (int32_t)p0;
  auto r = ipc::api_call("上传头像", params);
  return r.ok ? r.int_val : 0;
}

static intptr_t __stdcall mc_53c01a10bd1a(intptr_t, const uint8_t* data1, int32_t len1, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["bytes"] = util::bytes_b64(data1, len1);
  params["2"] = (int32_t)p1;
  auto r = ipc::api_call("上传群语音", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_1a434ae0db3f(intptr_t, const uint8_t* data1, int32_t len1, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["bytes"] = util::bytes_b64(data1, len1);
  params["2"] = (int32_t)p1;
  auto r = ipc::api_call("上传好友语音", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static bool __stdcall mc_19727698eba6(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = p2;
  auto r = ipc::api_call("设置管理", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_32495e7efe2b(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (intptr_t)p1;
  auto r = ipc::api_call("批量踢人", params);
  return r.ok && r.bool_val;
}

static void __stdcall mc_4d2ea6648df0(intptr_t, intptr_t, intptr_t, intptr_t, const uint8_t* data4, int32_t len4, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  if (p3) params["3"] = util::ansi_to_utf8(p3);
  params["bytes"] = util::bytes_b64(data4, len4);
  params["5"] = (int32_t)p4;
  params["6"] = (int32_t)p5;
  if (p6) params["7"] = util::ansi_to_utf8(p6);
  ipc::api_call("群签到", params);
}

static bool __stdcall mc_8f8e301285fe(intptr_t, intptr_t, intptr_t, const uint8_t* data3, int32_t len3, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  params["bytes"] = util::bytes_b64(data3, len3);
  params["4"] = (int32_t)p3;
  auto r = ipc::api_call("上传群文件", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_4b29dd2a05c2(intptr_t, intptr_t, const uint8_t* data2, int32_t len2, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  params["bytes"] = util::bytes_b64(data2, len2);
  params["3"] = (int32_t)p2;
  auto r = ipc::api_call("上传好友文件", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_2d984ab723f0(intptr_t, intptr_t, const uint8_t* data2, int32_t len2, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  params["bytes"] = util::bytes_b64(data2, len2);
  params["3"] = (int32_t)p2;
  auto r = ipc::api_call("取群文件下载地址", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_3ea1b2c2617d(intptr_t, intptr_t, const uint8_t* data2, int32_t len2, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  params["bytes"] = util::bytes_b64(data2, len2);
  params["3"] = (int32_t)p2;
  auto r = ipc::api_call("取好友文件下载地址", params);
  return r.ok && r.bool_val;
}

static intptr_t __stdcall mc_0f12f15fa42c(intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  if (p3) params["3"] = util::ansi_to_utf8(p3);
  auto r = ipc::api_call("取群视频下载地址", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static bool __stdcall mc_9c02493ade5d(intptr_t, intptr_t, const uint8_t* data2, int32_t len2, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  params["bytes"] = util::bytes_b64(data2, len2);
  params["3"] = (int32_t)p2;
  auto r = ipc::api_call("取好友视频下载地址", params);
  return r.ok && r.bool_val;
}

static int32_t __stdcall mc_6f95066fad54(intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  auto r = ipc::api_call("取群剩余艾特全体次数", params);
  return r.ok ? r.int_val : 0;
}

static intptr_t __stdcall mc_386795f11e51(intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  if (p2) params["2"] = util::ansi_to_utf8(p2);
  params["3"] = (int64_t)p3;
  auto r = ipc::api_call("发送频道消息", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_3d7c73fbff54(intptr_t, intptr_t, const uint8_t* data2, int32_t len2, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["bytes"] = util::bytes_b64(data2, len2);
  params["3"] = (int32_t)p2;
  auto r = ipc::api_call("上传频道图片", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static bool __stdcall mc_f0008451953e(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  (void)p1;
  auto r = ipc::api_call("取频道身份组", params);
  return r.ok && r.bool_val;
}

static int32_t __stdcall mc_8c3029aeb0e7(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = (int64_t)p2;
  auto r = ipc::api_call("设置频道身份", params);
  return r.ok ? r.int_val : 0;
}

static int32_t __stdcall mc_8b37065dd190(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = (int64_t)p2;
  auto r = ipc::api_call("取消频道身份", params);
  return r.ok ? r.int_val : 0;
}

static int32_t __stdcall mc_509d81eea1cb(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  (void)p1;
  auto r = ipc::api_call("获取频道成员信息", params);
  if (r.ok && !r.str_val.empty() && p1) { *p1 = util::ret_ansi(r.str_val); return 1; }
  if (p1) *p1 = util::ret_ansi("");
  return 0;
}

static int32_t __stdcall mc_28dcdad8eaf8(void) {
  json params = json::object();
  auto r = ipc::api_call("取自身频道id", params);
  return r.ok ? r.int_val : 0;
}

static bool __stdcall mc_8bf7f1f5a382(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  (void)p1;
  auto r = ipc::api_call("获取对方频道信息", params);
  return r.ok && r.bool_val;
}

static void __stdcall mc_ad018948638c(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = p2;
  ipc::api_call("踢出频道成员", params);
}

static bool __stdcall mc_dea328ef6e3d(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  (void)p1;
  auto r = ipc::api_call("获取频道直播间信息", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_7a5f193d03a8(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  (void)p2;
  auto r = ipc::api_call("获取频道直播间信息2", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_43b947c7b487(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  (void)p2;
  auto r = ipc::api_call("获取频道直播信息", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_9645018d722b(intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  (void)p1;
  auto r = ipc::api_call("获取所有子频道", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_7fd5d8c2f349(intptr_t) {
  json params = json::object();
  (void)p0;
  auto r = ipc::api_call("取频道列表", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_d264b56bb266(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  (void)p2;
  auto r = ipc::api_call("查询子频道浏览列表", params);
  return r.ok && r.bool_val;
}

static bool __stdcall mc_6d9651e52db6(intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  params["1"] = (int64_t)p1;
  (void)p2;
  auto r = ipc::api_call("创建频道私信对象", params);
  return r.ok && r.bool_val;
}

static void __stdcall mc_99e877c54970(intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  ipc::api_call("获取频道推送", params);
}

static intptr_t __stdcall mc_c7835bad3f3e(intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t, intptr_t) {
  json params = json::object();
  params["0"] = (int32_t)p0;
  params["1"] = (int64_t)p1;
  params["2"] = (int64_t)p2;
  params["3"] = (int64_t)p3;
  params["4"] = (int32_t)p4;
  params["5"] = (int32_t)p5;
  params["6"] = (int32_t)p6;
  if (p7) params["7"] = util::ansi_to_utf8(p7);
  if (p8) params["8"] = util::ansi_to_utf8(p8);
  if (p9) params["9"] = util::ansi_to_utf8(p9);
  auto r = ipc::api_call("SecretApi", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_ff9889a6e795(intptr_t, intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  if (p1) params["1"] = util::ansi_to_utf8(p1);
  auto r = ipc::api_call("提取图片文字", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static intptr_t __stdcall mc_ac5589514cc1(intptr_t) {
  json params = json::object();
  if (p0) params["0"] = util::ansi_to_utf8(p0);
  auto r = ipc::api_call("上传动态头像", params);
  if (r.ok && !r.str_val.empty()) return util::ret_ansi(r.str_val);
  return util::ret_ansi("");
}

static bool __stdcall mc_bb64497946e5(intptr_t) {
  json params = json::object();
  params["0"] = (int64_t)p0;
  auto r = ipc::api_call("是否为好友", params);
  return r.ok && r.bool_val;
}

std::string build_api_table_json() {
  json j = json::object();
  j["输出日志"] = (intptr_t)&mc_d3746b4fc90b;
  j["发送好友消息"] = (intptr_t)&mc_bc1cdb0fe5ab;
  j["发送群消息"] = (intptr_t)&mc_3a97abfcec6f;
  j["发送好友消息_纯文本"] = (intptr_t)&mc_5e8211fcded2;
  j["发送群消息_纯文本"] = (intptr_t)&mc_6db9782351a3;
  j["发送群临时消息"] = (intptr_t)&mc_6101609624c0;
  j["发送咨询消息"] = (intptr_t)&mc_026b1668883f;
  j["添加好友"] = (intptr_t)&mc_e49d6cddb96f;
  j["添加群"] = (intptr_t)&mc_dfba10915953;
  j["删除好友"] = (intptr_t)&mc_5a35d2b659bb;
  j["发送好友json消息"] = (intptr_t)&mc_c924ce65b0dc;
  j["发送群json消息"] = (intptr_t)&mc_d52d639300c4;
  j["取昵称"] = (intptr_t)&mc_9ba6d067c74f;
  j["取账号昵称"] = (intptr_t)&mc_bfd7c16718be;
  j["取群名称"] = (intptr_t)&mc_a4652423a049;
  j["获取skey"] = (intptr_t)&mc_1858c77087b5;
  j["获取pskey"] = (intptr_t)&mc_30ad3da3aebb;
  j["获取clientkey"] = (intptr_t)&mc_8f2f15d45e8a;
  j["取框架QQ"] = (intptr_t)&mc_2d96d27d9682;
  j["取好友列表"] = (intptr_t)&mc_ccaa7c20fec3;
  j["取群列表"] = (intptr_t)&mc_7d61b09709a7;
  j["取群成员列表"] = (intptr_t)&mc_1ccecddfdccc;
  j["取群成员名片"] = (intptr_t)&mc_cdf52e634949;
  j["取群简略信息"] = (intptr_t)&mc_261e929d2984;
  j["取管理层列表"] = (intptr_t)&mc_4e65c9d7e301;
  j["删除群成员"] = (intptr_t)&mc_b490ea85b529;
  j["禁言群成员"] = (intptr_t)&mc_e99ed4c8fcc1;
  j["全群禁言"] = (intptr_t)&mc_d908af8bf93d;
  j["退群"] = (intptr_t)&mc_41658d415cc3;
  j["是否被禁言"] = (intptr_t)&mc_1cfd4271fb1f;
  j["处理群验证事件"] = (intptr_t)&mc_83cc67f331d6;
  j["处理好友验证事件"] = (intptr_t)&mc_ec38b3a2fe88;
  j["QQ点赞"] = (intptr_t)&mc_e49932cd5ff5;
  j["查询好友信息"] = (intptr_t)&mc_3da66e66e458;
  j["发送好友xml消息"] = (intptr_t)&mc_3d1d260dbd68;
  j["发送群xml消息"] = (intptr_t)&mc_857d30f501a6;
  j["语音转文本"] = (intptr_t)&mc_93ecd3fe3ddd;
  j["文本转语音"] = (intptr_t)&mc_aa287fba1705;
  j["取语音下载地址"] = (intptr_t)&mc_a56c8c8c63e0;
  j["设置在线状态"] = (intptr_t)&mc_1862f804e004;
  j["推送群消息"] = (intptr_t)&mc_7dacdb6ec2af;
  j["推送私聊消息"] = (intptr_t)&mc_9e9b765af15c;
  j["推送事件消息"] = (intptr_t)&mc_76c6559490dc;
  j["是否开通QQ咨"] = (intptr_t)&mc_4fab4a1301e3;
  j["撤回群聊消息"] = (intptr_t)&mc_5a30814a699d;
  j["撤回私聊消息"] = (intptr_t)&mc_5853f1e454b0;
  j["分享音乐"] = (intptr_t)&mc_728d887af076;
  j["打好友电话"] = (intptr_t)&mc_a7df7cf0350f;
  j["拒绝好友电话"] = (intptr_t)&mc_cd68bd6bc24a;
  j["接受好友电话"] = (intptr_t)&mc_9df2df8375e8;
  j["置群成员专属头衔"] = (intptr_t)&mc_9c9c6ca7ad96;
  j["置签名"] = (intptr_t)&mc_8637d3b1ce20;
  j["修改资料"] = (intptr_t)&mc_8ba7b7aa18f6;
  j["戳一戳"] = (intptr_t)&mc_6c53459aa10b;
  j["设置群昵称"] = (intptr_t)&mc_2e36e97164dd;
  j["合并转发消息"] = (intptr_t)&mc_e75092af786b;
  j["上传涂鸦"] = (intptr_t)&mc_5e0de071be8e;
  j["上传群图片"] = (intptr_t)&mc_6bd844d37158;
  j["上传好友图片"] = (intptr_t)&mc_3400b8b4b156;
  j["上传头像"] = (intptr_t)&mc_131f1c3ca3c6;
  j["上传群语音"] = (intptr_t)&mc_53c01a10bd1a;
  j["上传好友语音"] = (intptr_t)&mc_1a434ae0db3f;
  j["设置管理"] = (intptr_t)&mc_19727698eba6;
  j["批量踢人"] = (intptr_t)&mc_32495e7efe2b;
  j["群签到"] = (intptr_t)&mc_4d2ea6648df0;
  j["上传群文件"] = (intptr_t)&mc_8f8e301285fe;
  j["上传好友文件"] = (intptr_t)&mc_4b29dd2a05c2;
  j["取群文件下载地址"] = (intptr_t)&mc_2d984ab723f0;
  j["取好友文件下载地址"] = (intptr_t)&mc_3ea1b2c2617d;
  j["取群视频下载地址"] = (intptr_t)&mc_0f12f15fa42c;
  j["取好友视频下载地址"] = (intptr_t)&mc_9c02493ade5d;
  j["取群剩余艾特全体次数"] = (intptr_t)&mc_6f95066fad54;
  j["发送频道消息"] = (intptr_t)&mc_386795f11e51;
  j["上传频道图片"] = (intptr_t)&mc_3d7c73fbff54;
  j["取频道身份组"] = (intptr_t)&mc_f0008451953e;
  j["设置频道身份"] = (intptr_t)&mc_8c3029aeb0e7;
  j["取消频道身份"] = (intptr_t)&mc_8b37065dd190;
  j["获取频道成员信息"] = (intptr_t)&mc_509d81eea1cb;
  j["取自身频道id"] = (intptr_t)&mc_28dcdad8eaf8;
  j["获取对方频道信息"] = (intptr_t)&mc_8bf7f1f5a382;
  j["踢出频道成员"] = (intptr_t)&mc_ad018948638c;
  j["获取频道直播间信息"] = (intptr_t)&mc_dea328ef6e3d;
  j["获取频道直播间信息2"] = (intptr_t)&mc_7a5f193d03a8;
  j["获取频道直播信息"] = (intptr_t)&mc_43b947c7b487;
  j["获取所有子频道"] = (intptr_t)&mc_9645018d722b;
  j["取频道列表"] = (intptr_t)&mc_7fd5d8c2f349;
  j["查询子频道浏览列表"] = (intptr_t)&mc_d264b56bb266;
  j["创建频道私信对象"] = (intptr_t)&mc_6d9651e52db6;
  j["获取频道推送"] = (intptr_t)&mc_99e877c54970;
  j["SecretApi"] = (intptr_t)&mc_c7835bad3f3e;
  j["提取图片文字"] = (intptr_t)&mc_ff9889a6e795;
  j["上传动态头像"] = (intptr_t)&mc_ac5589514cc1;
  j["是否为好友"] = (intptr_t)&mc_bb64497946e5;
  return j.dump();
}
} // namespace mcapi
