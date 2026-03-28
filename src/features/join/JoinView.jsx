import Button from "../../components/ui/Button";
import Card from "../../components/ui/Card";
import Input from "../../components/ui/Input";

export default function JoinView({ joinForm, onTokenChange, onSubmit, joinMessage, joinMessageIsError, onBack }) {
  return (
    <Card>
      <div className="section-head">
        <div>
          <p className="eyebrow">Join room</p>
          <h2>Enter the room token from the QR code.</h2>
        </div>
        <Button onClick={onBack} type="button" variant="subtle">
          Back
        </Button>
      </div>
      <form className="form-grid" onSubmit={onSubmit}>
        <Input label="Room token" name="token" onChange={onTokenChange} placeholder="Paste the token here" required value={joinForm.token} />
        <div className="form-actions join-actions">
          <Button type="submit" variant="primary">
            Request access
          </Button>
        </div>
      </form>
      <p className={`notice ${joinMessageIsError ? "notice--error" : ""}`}>{joinMessage}</p>
    </Card>
  );
}
