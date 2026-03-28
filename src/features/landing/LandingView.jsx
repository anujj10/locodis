import Button from "../../components/ui/Button";
import Card from "../../components/ui/Card";

export default function LandingView({ onCreateRoom, onJoinRoom }) {
  return (
    <Card className="hero-view">
      <p className="eyebrow">Start here</p>
      <h2>Create a room or join one that already exists.</h2>
      <p className="muted">
        Hosts get approval controls and member visibility. Guests only need the room token from the QR code.
      </p>
      <div className="hero-actions">
        <Button onClick={onCreateRoom} size="xl" type="button" variant="primary">
          Create room
        </Button>
        <Button onClick={onJoinRoom} size="xl" type="button" variant="ghost">
          Join room
        </Button>
      </div>
    </Card>
  );
}
