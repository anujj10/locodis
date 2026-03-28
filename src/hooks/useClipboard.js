import { useCallback } from "react";

export default function useClipboard({ shareLink, previewText, messageContents, setMessageContents, fileURL, setNotice }) {
  const writeClipboardText = useCallback(async (value) => {
    if (!value) {
      return false;
    }
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(value);
        return true;
      }
    } catch {}

    try {
      const textarea = document.createElement("textarea");
      textarea.value = value;
      textarea.setAttribute("readonly", "true");
      textarea.style.position = "fixed";
      textarea.style.left = "-9999px";
      textarea.style.opacity = "0";
      document.body.appendChild(textarea);
      textarea.focus();
      textarea.select();
      const copied = document.execCommand("copy");
      document.body.removeChild(textarea);
      return copied;
    } catch {
      return false;
    }
  }, []);

  const copyShareLink = useCallback(async () => {
    const value = shareLink;
    if (!value) {
      setNotice("Join link is not available yet.");
      return;
    }
    if (await writeClipboardText(value)) {
      setNotice("Share link copied.");
      return;
    }
    {
      setNotice("Could not copy the share link.");
    }
  }, [setNotice, shareLink, writeClipboardText]);

  const copyPreviewText = useCallback(async () => {
    if (!previewText.content) {
      return;
    }
    if (await writeClipboardText(previewText.content)) {
      setNotice("Message copied.");
      return;
    }
    {
      setNotice("Could not copy the message.");
    }
  }, [previewText.content, setNotice, writeClipboardText]);

  const copyMessageText = useCallback(
    async (fileID) => {
      let value = messageContents[fileID] || "";
      if (!value && fileURL) {
        try {
          const response = await fetch(fileURL(fileID, "content"));
          if (response.ok) {
            value = (await response.text()).trim();
            if (value && setMessageContents) {
              setMessageContents((current) => ({ ...current, [fileID]: value }));
            }
          }
        } catch {
          value = "";
        }
      }
      if (!value) {
        setNotice("Text is not available to copy yet.");
        return;
      }
      if (await writeClipboardText(value)) {
        setNotice("Text copied.");
        return;
      }
      {
        setNotice("Could not copy the text.");
      }
    },
    [fileURL, messageContents, setMessageContents, setNotice, writeClipboardText],
  );

  return {
    copyMessageText,
    copyPreviewText,
    copyShareLink,
  };
}
