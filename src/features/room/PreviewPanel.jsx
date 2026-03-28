import Button from "../../components/ui/Button";

export default function PreviewPanel({ selectedFile, previewText, fileURL, isTextMessage }) {
  return (
    <section className="view-card stack preview-shell">
      <div className="section-head">
        <div>
          <p className="eyebrow">Preview</p>
          <h2>File review</h2>
        </div>
      </div>
      <div className="preview-panel">{renderPreview(selectedFile, previewText, fileURL, isTextMessage)}</div>
    </section>
  );
}

function renderPreview(file, previewText, fileURL, isTextMessage) {
  if (!file) {
    return <p className="muted">Select a file to preview it here.</p>;
  }
  if (isTextMessage(file)) {
    return <p className="muted">Text messages stay in the message list.</p>;
  }
  const url = fileURL(file.id, "content");
  if (file.kind === "image") {
    return <img alt={file.name} src={url} />;
  }
  if (file.kind === "audio") {
    return <audio controls src={url} />;
  }
  if (file.kind === "video") {
    return <video controls src={url} />;
  }
  if (["text", "json", "code"].includes(file.kind)) {
    if (previewText.status === "loading") {
      return (
        <div className="loading-state">
          <span className="loading-spinner" />
          Loading preview for {file.name}...
        </div>
      );
    }
    if (previewText.status === "error") {
      return <p className="muted">Preview not available for this file.</p>;
    }
    return <pre>{previewText.content}</pre>;
  }
  return (
    <>
      <p className="muted">Binary preview is not available for this file type.</p>
      <Button as="a" href={fileURL(file.id, "download")} rel="noreferrer" target="_blank" variant="primary">
        Download file
      </Button>
    </>
  );
}
