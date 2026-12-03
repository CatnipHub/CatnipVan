import "./ActivityBar.css";
import type { BotInfo } from "@/types/catnipvan";

type Props = {
  bots: BotInfo[];
  activeBotId: string | null;
  onSelect: (id: string) => void;
};

function letter(botId: string) {
  const ch = botId.trim().charAt(0).toUpperCase();
  return ch || "?";
}

export function ActivityBar({ bots, activeBotId, onSelect }: Props) {
  return (
    <aside className="activity-bar" aria-label="Bots">
      {bots.length === 0 ? (
        <button type="button" className="bot-avatar active" title="无机器人">
          ?
        </button>
      ) : (
        bots.map((b) => {
          const id = String(b.botId ?? b.id ?? "");
          return (
            <button
              key={id}
              type="button"
              className={`bot-avatar${activeBotId === id ? " active" : ""}`}
              title={id}
              onClick={() => onSelect(id)}
            >
              {letter(id)}
            </button>
          );
        })
      )}
    </aside>
  );
}