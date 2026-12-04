import { ActivityBar } from "@/components/ActivityBar";
import { StatusBar } from "@/components/StatusBar";
import { TitleBar } from "@/components/TitleBar";
import { AppProvider, useApp } from "@/context/AppContext";
import { BotsView } from "@/views/BotsView";
import { KeywordView } from "@/views/KeywordView";
import { LogsView } from "@/views/LogsView";
import { MarketView } from "@/views/MarketView";
import { MessagesView } from "@/views/MessagesView";
import { OverviewView } from "@/views/OverviewView";
import { PluginsView } from "@/views/PluginsView";
import { SandboxView } from "@/views/SandboxView";
import { SettingsView } from "@/views/SettingsView";
import { WorkshopView } from "@/views/WorkshopView";
import { Agreement } from "@/views/Agreement";

function Main() {
  const { section, connection, settings, daemon } = useApp();
  if (settings && settings.agreementVersion !== settings.requiredAgreement) return <Agreement />;
  const view = (() => {
    switch (section) {
      case "overview":
        return <OverviewView />;
      case "messages":
        return <MessagesView />;
      case "logs":
        return <LogsView />;
      case "bots":
        return <BotsView />;
      case "plugins":
        return <PluginsView />;
      case "market":
        return <MarketView />;
      case "workshop":
        return <WorkshopView />;
      case "sandbox":
        return <SandboxView />;
      case "keyword":
        return <KeywordView />;
      case "settings":
        return <SettingsView />;
    }
  })();
  const offline = connection !== "connected" && section !== "settings" && section !== "logs";
  return (
    <div className="app-shell">
      <TitleBar />
      <div className="app-body">
        <ActivityBar />
        <div className="app-main">
          {offline ? (
            <div className="page">
              <div className="page-body">
                <div className="empty">
                  <b>{connection === "connecting" ? "正在连接 catnipvand…" : "尚未连接到 catnipvand"}</b>
                  <span>
                    {daemon?.managed && !daemon.running
                      ? "守护进程未运行，可在「设置 → 守护进程」中启动。"
                      : "请确认守护进程正在运行，或在状态栏点击「重新连接」。"}
                  </span>
                </div>
              </div>
            </div>
          ) : (
            view
          )}
        </div>
      </div>
      <StatusBar />
    </div>
  );
}

export default function App() {
  return (
    <AppProvider>
      <Main />
    </AppProvider>
  );
}
