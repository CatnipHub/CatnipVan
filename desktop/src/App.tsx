import { useCallback, useEffect, useState } from "react";
import { ActivityBar } from "@/components/ActivityBar";
import { NavSidebar } from "@/components/NavSidebar";
import { StatusBar } from "@/components/StatusBar";
import { TitleBar } from "@/components/TitleBar";
import { useConnectionStatus, rpc } from "@/hooks/useRpc";
import type { BotInfo, NavSection } from "@/types/catnipvan";
import { AdaptersView } from "@/views/AdaptersView";
import { BotsView } from "@/views/BotsView";
import { HostPluginsView } from "@/views/HostPluginsView";
import { KeywordView } from "@/views/KeywordView";
import { MessagesView } from "@/views/MessagesView";
import { SettingsView } from "@/views/SettingsView";
import { TxtlexView } from "@/views/TxtlexView";

function MainContent({ section }: { section: NavSection }) {
  switch (section) {
    case "messages":
      return <MessagesView />;
    case "bots":
      return <BotsView />;
    case "adapters":
      return <AdaptersView />;
    case "keyword":
      return <KeywordView />;
    case "txtlex":
      return <TxtlexView />;
    case "host":
      return <HostPluginsView />;
    case "settings":
      return <SettingsView />;
    default:
      return null;
  }
}

export default function App() {
  const [section, setSection] = useState<NavSection>("messages");
  const [bots, setBots] = useState<BotInfo[]>([]);
  const [activeBotId, setActiveBotId] = useState<string | null>(null);
  const { status, reconnect } = useConnectionStatus();
  const [syncing, setSyncing] = useState(false);

  const refreshBots = useCallback(async () => {
    try {
      const list = await rpc<BotInfo[]>("bots.list");
      setBots(list);
      if (!activeBotId && list[0]?.botId) setActiveBotId(String(list[0].botId));
    } catch {
      /* daemon offline */
    }
  }, [activeBotId]);

  useEffect(() => {
    refreshBots();
  }, [refreshBots, status]);

  const onSync = async () => {
    setSyncing(true);
    try {
      await rpc("ping");
      await reconnect();
      await refreshBots();
    } catch {
      await reconnect();
    } finally {
      setSyncing(false);
    }
  };

  const showListLayout = section !== "host" && section !== "settings";

  return (
    <div className="app-shell">
      <TitleBar />
      <div className="app-body">
        <ActivityBar bots={bots} activeBotId={activeBotId} onSelect={setActiveBotId} />
        <NavSidebar section={section} onSection={setSection} />
        <div style={{ flex: 1, display: "flex", minWidth: 0, minHeight: 0 }}>
          {showListLayout ? <MainContent section={section} /> : <MainContent section={section} />}
        </div>
      </div>
      <StatusBar
        connection={status}
        onSync={onSync}
        syncing={syncing}
        section={section}
        onSection={setSection}
      />
    </div>
  );
}