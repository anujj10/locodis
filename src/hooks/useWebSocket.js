import { useCallback, useEffect, useRef } from "react";

function clearTimer(ref) {
  if (ref.current) {
    clearInterval(ref.current);
    ref.current = null;
  }
}

export default function useWebSocket({
  stateRef,
  setConnectionState,
  pushEvent,
  describeEvent,
  fetchFiles,
  refreshApprovedState,
  refreshHostState,
  resetLocalSession,
  setNotice,
}) {
  const wsRef = useRef(null);
  const wsPingTimerRef = useRef(null);

  const disconnectWS = useCallback(() => {
    if (wsRef.current) {
      wsRef.current.close();
      wsRef.current = null;
    }
    clearTimer(wsPingTimerRef);
  }, []);

  const handleWSMessage = useCallback(
    (raw) => {
      if (raw === "PONG") {
        return;
      }
      try {
        const event = JSON.parse(raw);
        if (event.type === "UPLOAD_PROGRESS" && Number(event.payload?.received_percent || 0) >= 1) {
          return;
        }
        pushEvent(event.type, describeEvent(event));
        if (["FILE_UPLOADED", "FILE_DELETED"].includes(event.type)) {
          fetchFiles().catch(() => {});
        }
        if (
          ["MEMBER_CONNECTED", "MEMBER_DISCONNECTED", "MEMBER_APPROVED", "MEMBER_REJECTED", "MEMBER_REMOVED", "DEVICE_JOIN_REQUEST"].includes(
            event.type,
          ) &&
          stateRef.current.member?.role === "HOST"
        ) {
          refreshHostState().catch(() => {});
        }
        if (["MEMBER_CONNECTED", "MEMBER_DISCONNECTED", "MEMBER_APPROVED", "MEMBER_REJECTED", "MEMBER_REMOVED", "DEVICE_APPROVED", "DEVICE_REJECTED"].includes(event.type)) {
          refreshApprovedState().catch(() => {});
        }
        if (event.type === "MEMBER_REMOVED" && event.payload?.member_id === stateRef.current.member?.id) {
          setNotice("You were removed from the room.");
          resetLocalSession();
          return;
        }
        if (event.type === "ROOM_DELETED") {
          setNotice("Room closed.");
          resetLocalSession();
        }
      } catch {
        pushEvent("EVENT", raw);
      }
    },
    [describeEvent, fetchFiles, pushEvent, refreshApprovedState, refreshHostState, resetLocalSession, setNotice, stateRef],
  );

  const connectWS = useCallback(
    (relativeURL) => {
      const state = stateRef.current;
      if (!state.sessionToken) {
        return;
      }
      disconnectWS();

      const url = new URL(relativeURL, window.location.origin);
      url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
      const socket = new WebSocket(url);
      wsRef.current = socket;

      socket.addEventListener("open", () => {
        setConnectionState("Connected");
        clearTimer(wsPingTimerRef);
        wsPingTimerRef.current = setInterval(() => {
          if (socket.readyState === WebSocket.OPEN) {
            socket.send("PING");
          }
        }, 25000);
        refreshApprovedState().catch(() => {});
      });
      socket.addEventListener("message", (event) => handleWSMessage(event.data));
      socket.addEventListener("close", () => {
        clearTimer(wsPingTimerRef);
        if (wsRef.current === socket) {
          setConnectionState("Disconnected");
        }
      });
      socket.addEventListener("error", () => setConnectionState("Error"));
    },
    [disconnectWS, handleWSMessage, refreshApprovedState, setConnectionState, stateRef],
  );

  useEffect(() => disconnectWS, [disconnectWS]);

  return { connectWS, disconnectWS };
}
