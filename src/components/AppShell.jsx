import StatusPill from "./ui/StatusPill";
import Button from "./ui/Button";

export default function AppShell({ children, currentView, connectionText, syncing, onSync, onClearSession }) {
  return (
    <div className="page-shell">
      <header className="topbar">
        <div className="brand-block">
          <p className="eyebrow">LAN room sharing</p>
          <h1 className="brand-title">Locodis</h1>
          <p className="brand-subtitle">Fast room-based local sharing with approvals, previews, and live updates.</p>
        </div>
        {(currentView === "room" || currentView === "pending") && (
          <div className="topbar__actions">
            <StatusPill value={connectionText} />
            <Button className={syncing ? "is-loading" : ""} onClick={onSync} type="button" variant="subtle">
              {syncing ? "Syncing..." : "Restore session"}
            </Button>
            <Button onClick={onClearSession} type="button" variant="ghost">
              {currentView === "room" ? "Exit room" : "Clear session"}
            </Button>
          </div>
        )}
      </header>

      <main className="view-stack">{children}</main>
    </div>
  );
}
