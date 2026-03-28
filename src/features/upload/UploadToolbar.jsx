import Button from "../../components/ui/Button";

export default function UploadToolbar({
  uploadPickerText,
  messageDraft,
  onMessageDraftChange,
  onSendTextMessage,
  onRefreshFiles,
  onFilesSelected,
  fileInputRef,
}) {
  return (
    <div className="content-toolbar">
      <label className="toolbar-action toolbar-action--picker toolbar-card" htmlFor="file-input">
        <span className="toolbar-action__accent">Choose files</span>
        <span className="toolbar-action__meta">{uploadPickerText}</span>
      </label>
      <div className="toolbar-compose toolbar-card">
        <textarea
          className="toolbar-compose__input"
          onChange={onMessageDraftChange}
          placeholder="Type a plain message to share in the room..."
          rows="2"
          value={messageDraft}
        />
        <Button className="toolbar-action toolbar-action--compact toolbar-action--message" onClick={onSendTextMessage} type="button" variant="subtle">
          <span className="toolbar-action__accent">Send message</span>
          <span className="toolbar-action__meta">Share it instantly in the room</span>
        </Button>
      </div>
      <Button className="toolbar-action toolbar-action--picker toolbar-card" onClick={onRefreshFiles} type="button" variant="subtle">
        <span className="toolbar-action__accent">Refresh files</span>
        <span className="toolbar-action__meta">Sync files and room updates</span>
      </Button>
      <input className="upload-input" id="file-input" multiple onChange={onFilesSelected} ref={fileInputRef} type="file" />
    </div>
  );
}
