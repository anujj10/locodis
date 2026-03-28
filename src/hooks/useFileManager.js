import { useCallback } from "react";

const CHUNK_SIZE = 2 * 1024 * 1024;

export default function useFileManager({
  stateRef,
  updateAppState,
  request,
  authHeaders,
  ensureApproved,
  pushEvent,
  setNotice,
  fileInputRef,
  uploadJobs,
  setUploadJobs,
  messageDraft,
  setMessageDraft,
  messageContents,
  setMessageContents,
}) {
  const fetchFiles = useCallback(
    async (room = stateRef.current.room, token = stateRef.current.sessionToken, member = stateRef.current.member) => {
      ensureApproved({ ...stateRef.current, room, sessionToken: token, member });
      const payload = await request(`/api/v1/rooms/${room.id}/files`, {
        headers: { Authorization: `Bearer ${token}` },
      });
      updateAppState((current) => {
        const previewStillExists = (payload.files || []).some((file) => file.id === current.previewFileId);
        return {
          ...current,
          files: payload.files || [],
          previewFileId: previewStillExists ? current.previewFileId : "",
        };
      });
    },
    [ensureApproved, request, stateRef, updateAppState],
  );

  const uploadPayload = useCallback(
    async (payload, fileName) => {
      try {
        ensureApproved(stateRef.current);
        const jobID = safeRandomId();
        setUploadJobs((current) => [
          { id: jobID, fileName, progress: 0, label: "Preparing upload..." },
          ...current,
        ]);

        const initPayload = await request(`/api/v1/rooms/${stateRef.current.room.id}/uploads`, {
          method: "POST",
          headers: {
            ...authHeaders(),
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            file_name: fileName,
            size_bytes: payload.size,
            chunk_size_bytes: Math.min(CHUNK_SIZE, payload.size || CHUNK_SIZE),
          }),
        });

        const chunkSize = initPayload.chunk_size_bytes;
        for (let chunkIndex = 0; chunkIndex < initPayload.total_chunks; chunkIndex += 1) {
          const start = chunkIndex * chunkSize;
          const end = Math.min(start + chunkSize, payload.size);
          const chunk = payload.slice(start, end);
          const uploadResult = await request(`/api/v1/rooms/${stateRef.current.room.id}/uploads/${initPayload.id}/chunks/${chunkIndex}`, {
            method: "PUT",
            headers: authHeaders(),
            body: chunk,
          });
          const receivedChunks = uploadResult.upload?.received_chunks ?? uploadResult.received_chunks ?? chunkIndex + 1;
          setUploadJobs((current) =>
            current.map((job) =>
              job.id === jobID
                ? {
                    ...job,
                    progress: receivedChunks / initPayload.total_chunks,
                    label: `Chunk ${receivedChunks}/${initPayload.total_chunks}`,
                  }
                : job,
            ),
          );
        }

        setUploadJobs((current) =>
          current.map((job) => (job.id === jobID ? { ...job, progress: 1, label: "Complete" } : job)),
        );

        await fetchFiles();
        window.setTimeout(() => {
          setUploadJobs((current) =>
            current.map((job) => (job.id === jobID ? { ...job, removing: true } : job)),
          );
        }, 1500);
        window.setTimeout(() => {
          setUploadJobs((current) => current.filter((job) => job.id !== jobID));
        }, 2000);
      } catch (error) {
        pushEvent("UPLOAD_ERROR", `${fileName}: ${error.message}`);
        setNotice(error.message);
      }
    },
    [authHeaders, ensureApproved, fetchFiles, pushEvent, request, setNotice, stateRef],
  );

  const uploadFile = useCallback(
    async (file) => {
      await uploadPayload(file, file.name);
    },
    [uploadPayload],
  );

  const onFilesSelected = useCallback(
    async (event) => {
      const files = Array.from(event.target.files || []);
      updateAppState((current) => ({
        ...current,
        uploadPickerText: files.length === 0 ? "No file chosen" : `${files.length} file${files.length === 1 ? "" : "s"} selected`,
      }));
      for (const file of files) {
        await uploadFile(file);
      }
      if (fileInputRef.current) {
        fileInputRef.current.value = "";
      }
      updateAppState((current) => ({ ...current, uploadPickerText: "No file chosen" }));
    },
    [fileInputRef, updateAppState, uploadFile],
  );

  const sendTextMessage = useCallback(async () => {
    if (!messageDraft.trim()) {
      return;
    }
    const timestamp = new Date().toISOString().replaceAll(":", "-");
    const payload = new Blob([messageDraft.trim()], { type: "text/plain" });
    await uploadPayload(payload, `message-${timestamp}`);
    setMessageDraft("");
  }, [messageDraft, setMessageDraft, uploadPayload]);

  const handleDeleteFile = useCallback(
    async (fileID) => {
      try {
        await request(`/api/v1/rooms/${stateRef.current.room.id}/files/${fileID}`, {
          method: "DELETE",
          headers: authHeaders(),
        });
        await fetchFiles();
      } catch (error) {
        setNotice(error.message);
      }
    },
    [authHeaders, fetchFiles, request, setNotice, stateRef],
  );

  return {
    fetchFiles,
    handleDeleteFile,
    onFilesSelected,
    sendTextMessage,
  };
}

function safeRandomId() {
  if (window.crypto?.getRandomValues) {
    const values = new Uint8Array(16);
    window.crypto.getRandomValues(values);
    return Array.from(values, (value) => value.toString(16).padStart(2, "0")).join("");
  }
  return `host-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}
