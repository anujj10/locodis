import Button from "../../components/ui/Button";
import Card from "../../components/ui/Card";
import Input from "../../components/ui/Input";

export default function RoomHostPanel({
  shareLink,
  roomToken,
  pendingRequests,
  members,
  onCopyShareLink,
  onRefreshHost,
  onApprove,
  onRemoveMember,
  isHost,
}) {
  return (
    <div className="host-panel stack">
      <div className="section-head">
        <div>
          <p className="eyebrow">Host controls</p>
          <h3>Invite and approve members</h3>
        </div>
        <Button onClick={onRefreshHost} type="button" variant="subtle">
          Refresh host panel
        </Button>
      </div>

      <div className="share-grid">
        <Input label="Share link" readOnly value={shareLink} />
        <Input label="Room token" readOnly value={roomToken} />
      </div>
      <div className="form-actions">
        <Button onClick={onCopyShareLink} type="button" variant="primary">
          Copy link
        </Button>
      </div>

      <Card className="host-section">
        <div className="section-head">
          <h3>Pending requests</h3>
        </div>
        <div className="member-list member-list--stacked">
          {pendingRequests.map((member) => (
            <div className="member-card member-card--wide" key={member.id}>
              <div>
                <strong>{member.label}</strong>
                <p className="muted">Requested {new Date(member.requested_at).toLocaleTimeString()}</p>
              </div>
              <div className="form-actions">
                <Button onClick={() => onApprove(member.id, "approve")} type="button" variant="primary">
                  Approve
                </Button>
                <Button onClick={() => onApprove(member.id, "reject")} type="button" variant="danger">
                  Reject
                </Button>
              </div>
            </div>
          ))}
        </div>
        {pendingRequests.length === 0 && <p className="muted">No pending requests.</p>}
      </Card>

      <Card className="host-section">
        <div className="section-head">
          <h3>Room members</h3>
        </div>
        <div className="member-list member-list--stacked">
          {members.map((member) => {
            const canRemove = isHost && member.role !== "HOST";
            return (
              <div className="member-card member-card--wide" key={member.id}>
                <div>
                  <strong>{member.label}</strong>
                  <p className="muted">{`${member.role} member ${member.connected ? "- online" : "- offline"}`}</p>
                </div>
                {canRemove && (
                  <div className="form-actions">
                    <Button onClick={() => onRemoveMember(member.id)} type="button" variant="danger">
                      Remove
                    </Button>
                  </div>
                )}
              </div>
            );
          })}
        </div>
        {members.length === 0 && <p className="muted">No members in this room yet.</p>}
      </Card>
    </div>
  );
}
