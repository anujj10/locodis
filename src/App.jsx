import { useEffect, useMemo, useRef } from "react";
import AppShell from "./components/AppShell";
import EventLog from "./components/EventLog";
import LandingView from "./features/landing/LandingView";
import JoinView from "./features/join/JoinView";
import PendingView from "./features/pending/PendingView";
import RoomView from "./features/room/RoomView";
import useClipboard from "./hooks/useClipboard";
import useFileManager from "./hooks/useFileManager";
import usePolling from "./hooks/usePolling";
import useRoomSession from "./hooks/useRoomSession";
import useWebSocket from "./hooks/useWebSocket";
import useAppStore, { initialAppState } from "./store/useAppStore";

const SESSION_KEY = "locodis.session";
const HOST_KEY_STORAGE = "locodis.hostKey";

export default function App() {
  const { state, actions } = useAppStore();
  const { appState, joinForm, previewText, messageDraft, messageContents, uploadJobs } = state;
  const { updateAppState, setJoinForm, setPreviewText, setMessageDraft, setMessageContents, setUploadJobs, resetSession } = actions;
  const stateRef = useRef(initialAppState);
  const fileInputRef = useRef(null);
  useEffect(() => {
    stateRef.current = appState;
  }, [appState]);

  const authHeaders = () => ({ Authorization: `Bearer ${stateRef.current.sessionToken}` });
  const isHost = appState.member?.role === "HOST";
  const isApproved = appState.member?.status === "APPROVED";

  const selectedPreviewFile = useMemo(
    () => appState.files.find((file) => file.id === appState.previewFileId) || null,
    [appState.files, appState.previewFileId],
  );
  const selectedPreviewPanelFile = selectedPreviewFile && !isTextMessage(selectedPreviewFile) ? selectedPreviewFile : null;

  const connectedCount = useMemo(() => {
    if (isHost && appState.members.length > 0) {
      return appState.members.filter((member) => member.connected).length;
    }
    return appState.room?.active_connections || 0;
  }, [appState.members, appState.room?.active_connections, isHost]);

  const shareLink = useMemo(() => appState.share?.join_link || getJoinLink(appState.share?.token), [appState.share?.join_link, appState.share?.token]);
  const {
    fetchFiles,
    handleDeleteFile,
    onFilesSelected,
    sendTextMessage,
  } = useFileManager({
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
  });
  const { copyMessageText, copyShareLink } = useClipboard({
    shareLink,
    previewText,
    messageContents,
    setMessageContents,
    fileURL,
    setNotice,
  });
  const { connectWS, disconnectWS } = useWebSocket({
    stateRef,
    setConnectionState,
    pushEvent,
    describeEvent,
    fetchFiles,
    refreshApprovedState,
    refreshHostState,
    resetLocalSession,
    setNotice,
  });
  const { applySessionPayload, clearSession, createRoom, join, restoreSession, syncRoomState } = useRoomSession({
    appState,
    joinForm,
    setJoinForm,
    stateRef,
    updateAppState,
    request,
    authHeaders,
    getHostKey,
    setJoinMessage,
    setNotice,
    refreshApprovedState,
    refreshHostState,
    fetchFiles,
    connectWS,
    resetLocalSession,
  });
  usePolling({
    appState,
    stateRef,
    updateAppState,
    applySessionPayload,
    request,
    authHeaders,
    refreshApprovedState,
    refreshHostState,
    connectWS,
    setNotice,
  });

  const roomNotice = useMemo(() => {
    if (!appState.accessMessage) {
      return "";
    }
    if (!isHost && isApproved && appState.accessMessage === initialAppState.accessMessage) {
      return "";
    }
    return appState.accessMessage;
  }, [appState.accessMessage, isApproved, isHost]);

  const expiryWarning = useMemo(() => {
    if (!appState.room?.expires_at || !isApproved) {
      return null;
    }
    if (appState.dismissedExpiryAt === appState.room.expires_at) {
      return null;
    }
    const msLeft = new Date(appState.room.expires_at).getTime() - Date.now();
    if (msLeft > 180000 || msLeft <= 0) {
      return null;
    }
    const minutesLeft = Math.max(1, Math.ceil(msLeft / 60000));
    return `This room will close in about ${minutesLeft} minute${minutesLeft === 1 ? "" : "s"} unless there is new activity.`;
  }, [appState.dismissedExpiryAt, appState.room?.expires_at, isApproved]);

  useEffect(() => {
    if (!selectedPreviewFile || isTextMessage(selectedPreviewFile)) {
      setPreviewText({ status: "idle", content: "" });
      return undefined;
    }
    if (["text", "json", "code"].includes(selectedPreviewFile.kind)) {
      const controller = new AbortController();
      setPreviewText({ status: "loading", content: "" });
      fetch(fileURL(selectedPreviewFile.id, "content", stateRef.current), {
        signal: controller.signal,
      })
        .then(async (response) => {
          if (!response.ok) {
            throw new Error("Preview failed");
          }
          return response.text();
        })
        .then((text) => {
          setPreviewText({
            status: "ready",
            content: text.slice(0, 12000),
          });
        })
        .catch(() => {
          setPreviewText({ status: "error", content: "" });
        });
      return () => controller.abort();
    }
    setPreviewText({ status: "idle", content: "" });
    return undefined;
  }, [selectedPreviewFile]);

  useEffect(() => {
    const textFiles = appState.files.filter(isTextMessage);
    if (textFiles.length === 0) {
      setMessageContents({});
      return;
    }

    const controller = new AbortController();
    const missingFiles = textFiles.filter((file) => !messageContents[file.id]);

    if (missingFiles.length > 0) {
      Promise.all(
        missingFiles.map(async (file) => {
          const response = await fetch(fileURL(file.id, "content", stateRef.current), {
            signal: controller.signal,
          });
          if (!response.ok) {
            throw new Error("Message preview failed");
          }
          const text = await response.text();
          return [file.id, text.trim()] ;
        }),
      )
        .then((entries) => {
          setMessageContents((current) => {
            const next = { ...current };
            for (const [fileID, text] of entries) {
              next[fileID] = text || "(empty message)";
            }
            return next;
          });
        })
        .catch(() => {});
    }

    setMessageContents((current) => {
      const next = {};
      for (const file of textFiles) {
        if (current[file.id]) {
          next[file.id] = current[file.id];
        }
      }
      return next;
    });

    return () => controller.abort();
  }, [appState.files, appState.sessionToken]);

  function stopTransientWork() {
    disconnectWS();
  }

  function resetLocalSession() {
    localStorage.removeItem(SESSION_KEY);
    stopTransientWork();
    resetSession();
  }

  async function refreshApprovedState(sessionTokenOverride) {
    const token = sessionTokenOverride || stateRef.current.sessionToken;
    if (!token) {
      return;
    }
    const wasApproved = stateRef.current.member?.status === "APPROVED";
    const session = await request("/api/v1/session", {
      headers: { Authorization: `Bearer ${token}` },
    });
    applySessionPayload(session);
    updateAppState((current) => ({
      ...current,
      room: session.room || current.room,
      member: session.member || current.member,
      share: session.share ? { ...current.share, ...session.share } : current.share,
      currentView: session.member?.status === "APPROVED" ? "room" : "pending",
    }));
    if (session.member?.status === "APPROVED" && session.room) {
      await fetchFiles(session.room, token, session.member);
      if (!wasApproved) {
        connectWS(`/api/v1/ws?session=${encodeURIComponent(token)}`);
      }
    }
    if (session.member?.role === "HOST" && session.member?.status === "APPROVED") {
      await refreshHostState(session, token);
    }
  }

  async function refreshHostState(sessionPayload, sessionTokenOverride) {
    const role = sessionPayload?.member?.role || stateRef.current.member?.role;
    if (role !== "HOST") {
      return;
    }
    const hostRoomID = sessionPayload?.room?.id || stateRef.current.room?.id;
    const token = sessionTokenOverride || sessionPayload?.session_token || stateRef.current.sessionToken;
    const headers = { Authorization: `Bearer ${token}` };

    const [freshSessionPayload, requestsPayload, membersPayload] = await Promise.all([
      sessionPayload
        ? Promise.resolve({ room: sessionPayload.room, member: sessionPayload.member, share: sessionPayload.share })
        : request("/api/v1/session", { headers }),
      request(`/api/v1/rooms/${hostRoomID}/requests`, { headers }),
      request(`/api/v1/rooms/${hostRoomID}/members`, { headers }),
    ]);

    applySessionPayload(freshSessionPayload);
    updateAppState((current) => ({
      ...current,
      pendingRequests: requestsPayload.requests || [],
      members: membersPayload.members || [],
    }));
  }

  function pushEvent(type, message) {
    updateAppState((current) => ({
      ...current,
      events: [{ type, message, timestamp: new Date().toISOString() }, ...current.events].slice(0, 18),
    }));
  }

  async function handleApproval(memberID, action) {
    try {
      await request(`/api/v1/rooms/${stateRef.current.room.id}/requests/${memberID}/${action}`, {
        method: "POST",
        headers: authHeaders(),
      });
      await refreshHostState();
    } catch (error) {
      setNotice(error.message);
    }
  }

  async function removeMember(memberID) {
    try {
      await request(`/api/v1/rooms/${stateRef.current.room.id}/members/${memberID}`, {
        method: "DELETE",
        headers: authHeaders(),
      });
      await refreshHostState();
    } catch (error) {
      setNotice(error.message);
    }
  }

  function setJoinMessage(message, isError = false) {
    updateAppState((current) => ({
      ...current,
      joinMessage: message,
      joinMessageIsError: isError,
    }));
  }

  function setNotice(message) {
    updateAppState((current) => ({ ...current, accessMessage: message }));
  }

  function setConnectionState(message) {
    updateAppState((current) => ({ ...current, connectionText: message }));
  }

  return (
    <>
      <AppShell currentView={appState.currentView} connectionText={appState.connectionText} onClearSession={clearSession} onSync={syncRoomState} syncing={appState.syncing}>
        {appState.currentView === "landing" && <LandingView onCreateRoom={createRoom} onJoinRoom={() => updateAppState((current) => ({ ...current, currentView: "join" }))} />}

        {appState.currentView === "join" && (
          <JoinView
            joinForm={joinForm}
            joinMessage={appState.joinMessage}
            joinMessageIsError={appState.joinMessageIsError}
            onBack={() => updateAppState((current) => ({ ...current, currentView: "landing" }))}
            onTokenChange={(event) => setJoinForm((current) => ({ ...current, token: event.target.value }))}
            onSubmit={join}
          />
        )}

        {appState.currentView === "pending" && <PendingView pendingStatusText={appState.pendingStatusText} room={appState.room} />}

        {appState.currentView === "room" && (
          <RoomView
            connectedCount={connectedCount}
            expiryWarning={expiryWarning}
            fileInputRef={fileInputRef}
            files={appState.files}
            fileURL={(fileID, mode) => fileURL(fileID, mode, appState)}
            formatBytes={formatBytes}
            isApproved={isApproved}
            isHost={isHost}
            isTextMessage={isTextMessage}
            members={appState.members}
            messageContents={messageContents}
            messageDraft={messageDraft}
            onApprove={handleApproval}
            onCopyMessageText={copyMessageText}
            onCopyShareLink={copyShareLink}
            onDeleteFile={handleDeleteFile}
            onDismissExpiry={() =>
              updateAppState((current) => ({
                ...current,
                dismissedExpiryAt: current.room?.expires_at || "",
              }))
            }
            onFilesSelected={onFilesSelected}
            onMessageDraftChange={(event) => setMessageDraft(event.target.value)}
            onPreviewFile={(fileID) => updateAppState((current) => ({ ...current, previewFileId: fileID }))}
            onRefreshFiles={() => refreshApprovedState().catch(() => {})}
            onRefreshHost={() => refreshHostState().catch(() => {})}
            onRemoveMember={removeMember}
            onSendTextMessage={sendTextMessage}
            pendingRequests={appState.pendingRequests}
            previewText={previewText}
            room={appState.room}
            roomNotice={roomNotice}
            selectedPreviewFile={selectedPreviewPanelFile}
            shareLink={shareLink}
            roomToken={appState.share?.token || ""}
            uploadJobs={uploadJobs}
            uploadPickerText={appState.uploadPickerText}
          />
        )}
      </AppShell>
      <EventLog
        events={appState.events}
        onDismiss={(index) =>
          updateAppState((current) => ({
            ...current,
            events: current.events.filter((_, eventIndex) => eventIndex !== index),
          }))
        }
      />
    </>
  );
}

function clearTimer(ref) {
  if (ref.current) {
    clearInterval(ref.current);
    ref.current = null;
  }
}

function getJoinLink(token) {
  if (!token) {
    return "";
  }
  return `${window.location.origin}/?token=${encodeURIComponent(token)}`;
}

function fileURL(fileID, mode, state) {
  return `/api/v1/rooms/${state.room.id}/files/${fileID}/${mode}?token=${encodeURIComponent(state.sessionToken)}`;
}

function ensureApproved(state) {
  if (!state.sessionToken || !state.room?.id || state.member?.status !== "APPROVED") {
    throw new Error("You need an approved room session first.");
  }
}

function getHostKey() {
  let hostKey = localStorage.getItem(HOST_KEY_STORAGE);
  if (!hostKey) {
    hostKey = safeRandomId();
    localStorage.setItem(HOST_KEY_STORAGE, hostKey);
  }
  return hostKey;
}

function safeRandomId() {
  if (window.crypto?.getRandomValues) {
    const values = new Uint8Array(16);
    window.crypto.getRandomValues(values);
    return Array.from(values, (value) => value.toString(16).padStart(2, "0")).join("");
  }
  return `host-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

async function request(url, init = {}) {
  const response = await fetch(url, init);
  if (!response.ok) {
    let message = `Request failed (${response.status})`;
    try {
      const payload = await response.json();
      message = payload.error || message;
    } catch {}
    throw new Error(message);
  }
  if (response.status === 204) {
    return {};
  }
  return response.json();
}

function formatBytes(bytes) {
  if (bytes < 1024) {
    return `${bytes} B`;
  }
  const units = ["KB", "MB", "GB"];
  let value = bytes / 1024;
  let unit = units[0];
  for (let index = 1; index < units.length && value >= 1024; index += 1) {
    value /= 1024;
    unit = units[index];
  }
  return `${value.toFixed(value >= 100 ? 0 : 1)} ${unit}`;
}

function describeEvent(event) {
  switch (event.type) {
    case "CONNECTED":
      return "Live room channel connected.";
    case "DEVICE_JOIN_REQUEST":
      return `${event.payload?.label || "Guest"} requested access.`;
    case "DEVICE_APPROVED":
      return `${event.payload?.label || "Guest"} was approved.`;
    case "DEVICE_REJECTED":
      return `${event.payload?.label || "Guest"} was rejected.`;
    case "MEMBER_CONNECTED":
      return `${event.payload?.label || "Member"} connected.`;
    case "MEMBER_DISCONNECTED":
      return `${event.payload?.label || "Member"} disconnected.`;
    case "MEMBER_REMOVED":
      return `${event.payload?.label || "Member"} was removed.`;
    case "UPLOAD_PROGRESS":
      return `${event.payload?.file_name || "File"} is ${(Number(event.payload?.received_percent || 0) * 100).toFixed(0)}% uploaded.`;
    case "FILE_UPLOADED":
      return `${event.payload?.name || "File"} is ready.`;
    case "FILE_DELETED":
      return `File ${event.payload?.file_id || ""} was deleted.`;
    case "ROOM_EXPIRING_SOON":
      return "Room will expire in about 3 minutes.";
    case "ROOM_EXPIRING":
      return "Room is expiring now.";
    case "ROOM_DELETED":
      return "Room closed.";
    default:
      return `${event.type} received.`;
  }
}

function isTextMessage(file) {
  const kind = String(file.kind || "").toLowerCase();
  const mimeType = String(file.mime_type || "").toLowerCase();
  const name = String(file.name || "").toLowerCase();
  return kind === "text" && mimeType.startsWith("text/plain") && name.startsWith("message-");
}

