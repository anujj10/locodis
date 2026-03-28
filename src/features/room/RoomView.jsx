import Button from "../../components/ui/Button";
import FileGrid from "./FileGrid";
import PreviewPanel from "./PreviewPanel";
import RoomHostPanel from "./RoomHostPanel";
import ProgressBar from "../../components/ui/ProgressBar";
import UploadToolbar from "../upload/UploadToolbar";

export default function RoomView({
  room,
  isHost,
  isApproved,
  connectedCount,
  roomNotice,
  expiryWarning,
  onDismissExpiry,
  shareLink,
  pendingRequests,
  members,
  onCopyShareLink,
  onRefreshHost,
  onApprove,
  onRemoveMember,
  roomToken,
  uploadPickerText,
  messageDraft,
  onMessageDraftChange,
  onSendTextMessage,
  onRefreshFiles,
  onFilesSelected,
  fileInputRef,
  uploadJobs,
  files,
  messageContents,
  selectedPreviewFile,
  previewText,
  fileURL,
  isTextMessage,
  formatBytes,
  onCopyMessageText,
  onDeleteFile,
  onPreviewFile,
}) {
  return (
    <section className="room-layout">
      <section className="view-card stack">
        <div className="section-head section-head--room">
          <div>
            <p className="eyebrow">Room</p>
            <h2>{room ? "Session active" : "Not joined"}</h2>
          </div>
          <div className="meta-strip">
            <span className="meta-chip">{isHost ? "Host" : "Guest"}</span>
            <span className="meta-chip">{room?.expires_at ? `Expires ${new Date(room.expires_at).toLocaleTimeString()}` : "Expires -"}</span>
            <span className="meta-chip">{connectedCount} connected</span>
          </div>
        </div>

        {roomNotice && <p className="notice">{roomNotice}</p>}

        {expiryWarning && (
          <div className="expiry-banner">
            <div>
              <strong>Room warning</strong>
              <p className="muted">{expiryWarning}</p>
            </div>
            <Button onClick={onDismissExpiry} type="button" variant="subtle">
              Dismiss
            </Button>
          </div>
        )}

        {isHost && isApproved && (
          <RoomHostPanel
            isHost={isHost}
            members={members}
            onApprove={onApprove}
            onCopyShareLink={onCopyShareLink}
            onRefreshHost={onRefreshHost}
            onRemoveMember={onRemoveMember}
            pendingRequests={pendingRequests}
            shareLink={shareLink}
            roomToken={roomToken}
          />
        )}
      </section>

      <section className="view-card stack files-shell">
        <div className="section-head section-head--files">
          <div>
            <p className="eyebrow">Shared files</p>
            <h2>Upload and browse</h2>
          </div>
        </div>

        <UploadToolbar
          fileInputRef={fileInputRef}
          messageDraft={messageDraft}
          onFilesSelected={onFilesSelected}
          onMessageDraftChange={onMessageDraftChange}
          onRefreshFiles={onRefreshFiles}
          onSendTextMessage={onSendTextMessage}
          uploadPickerText={uploadPickerText}
        />

        <div className="upload-panel">
          <div className="upload-queue">
            {uploadJobs.map((job) => (
              <div className={`upload-job ${job.removing ? "upload-job--exiting" : ""}`} key={job.id}>
                <strong>{job.fileName}</strong>
                <p className="muted">{job.label}</p>
                <ProgressBar progress={job.progress} />
              </div>
            ))}
          </div>
        </div>

        <FileGrid
          fileURL={fileURL}
          files={files}
          formatBytes={formatBytes}
          isTextMessage={isTextMessage}
          messageContents={messageContents}
          onCopyMessageText={onCopyMessageText}
          onDeleteFile={onDeleteFile}
          onPreviewFile={onPreviewFile}
        />

        {files.length === 0 && <p className="muted">No files in this room yet.</p>}
      </section>

      <PreviewPanel
        fileURL={fileURL}
        isTextMessage={isTextMessage}
        previewText={previewText}
        selectedFile={selectedPreviewFile}
      />
    </section>
  );
}
