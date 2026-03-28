import Card from "../../components/ui/Card";

export default function PendingView({ room, pendingStatusText }) {
  return (
    <Card>
      <p className="eyebrow">Waiting room</p>
      <h2>Your request has been sent to the host.</h2>
      <p className="muted">{room ? `Room ${room.id} is waiting for host approval.` : "Keep this page open while the host reviews your request."}</p>
      <div className="waiting-badge">{pendingStatusText}</div>
    </Card>
  );
}
