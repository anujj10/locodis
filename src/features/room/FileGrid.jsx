import Button from "../../components/ui/Button";

export default function FileGrid({
  files,
  messageContents,
  onCopyMessageText,
  onDeleteFile,
  onPreviewFile,
  fileURL,
  isTextMessage,
  formatBytes,
}) {
  return (
    <div className="file-grid">
      {files.map((file) => (
        <article className="file-card" key={file.id}>
          <div className="file-card__head">
            <div>
              <p className="file-kind">{isTextMessage(file) ? "message" : file.kind || "binary"}</p>
              <h3 className="file-name">{isTextMessage(file) ? "Shared message" : file.name}</h3>
            </div>
            {!isTextMessage(file) && <p className="file-size">{formatBytes(file.size_bytes)}</p>}
          </div>
          {isTextMessage(file) ? (
            <>
              <p className="file-text-body">{messageContents[file.id] || "Loading text..."}</p>
              <p className="file-meta">Sent {new Date(file.created_at).toLocaleString()}</p>
              <div className="file-actions">
                <Button onClick={() => onCopyMessageText(file.id)} type="button" variant="ghost">
                  Copy
                </Button>
                <Button onClick={() => onDeleteFile(file.id)} type="button" variant="danger">
                  Delete
                </Button>
              </div>
            </>
          ) : (
            <>
              <p className="file-meta">
                {file.mime_type} {"\u2022"} {new Date(file.created_at).toLocaleString()}
              </p>
              <div className="file-actions">
                <Button onClick={() => onPreviewFile(file.id)} type="button" variant="subtle">
                  Preview
                </Button>
                <Button as="a" href={fileURL(file.id, "download")} rel="noreferrer" target="_blank" variant="ghost">
                  Download
                </Button>
                <Button onClick={() => onDeleteFile(file.id)} type="button" variant="danger">
                  Delete
                </Button>
              </div>
            </>
          )}
        </article>
      ))}
    </div>
  );
}
