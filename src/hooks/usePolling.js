import { useEffect, useRef } from "react";

function clearTimer(ref) {
  if (ref.current) {
    clearInterval(ref.current);
    ref.current = null;
  }
}

export default function usePolling({
  appState,
  stateRef,
  updateAppState,
  applySessionPayload,
  request,
  authHeaders,
  refreshApprovedState,
  refreshHostState,
  setNotice,
}) {
  const updateAppStateRef = useRef(updateAppState);
  const applySessionPayloadRef = useRef(applySessionPayload);
  const requestRef = useRef(request);
  const authHeadersRef = useRef(authHeaders);
  const refreshApprovedStateRef = useRef(refreshApprovedState);
  const refreshHostStateRef = useRef(refreshHostState);
  const setNoticeRef = useRef(setNotice);
  const pendingPollerRef = useRef(null);
  const hostPollerRef = useRef(null);
  const expiryTimerRef = useRef(null);

  useEffect(() => {
    updateAppStateRef.current = updateAppState;
    applySessionPayloadRef.current = applySessionPayload;
    requestRef.current = request;
    authHeadersRef.current = authHeaders;
    refreshApprovedStateRef.current = refreshApprovedState;
    refreshHostStateRef.current = refreshHostState;
    setNoticeRef.current = setNotice;
  }, [applySessionPayload, authHeaders, refreshApprovedState, refreshHostState, setNotice, updateAppState]);

  useEffect(() => {
    const shouldPollPending = appState.currentView === "pending" && appState.sessionToken;
    if (!shouldPollPending) {
      clearTimer(pendingPollerRef);
      return undefined;
    }

    if (pendingPollerRef.current) {
      return undefined;
    }

    pendingPollerRef.current = setInterval(async () => {
      try {
        const payload = await requestRef.current("/api/v1/session", { headers: authHeadersRef.current() });
        applySessionPayloadRef.current(payload);
        updateAppStateRef.current((current) => ({
          ...current,
          pendingStatusText: payload.member?.status === "REJECTED" ? "Request rejected" : "Waiting for approval...",
        }));
        if (payload.member?.status === "APPROVED") {
          clearTimer(pendingPollerRef);
          updateAppStateRef.current((current) => ({ ...current, currentView: "room" }));
          await refreshApprovedStateRef.current();
          setNoticeRef.current("Host approved your request.");
        } else if (payload.member?.status === "REJECTED") {
          clearTimer(pendingPollerRef);
          updateAppStateRef.current((current) => ({
            ...current,
            pendingStatusText: "The host rejected your request.",
          }));
        }
      } catch (error) {
        updateAppStateRef.current((current) => ({ ...current, pendingStatusText: error.message }));
      }
    }, 3000);

    return () => clearTimer(pendingPollerRef);
    }, [appState.currentView, appState.sessionToken, stateRef]);

  useEffect(() => {
    const isHost = appState.member?.role === "HOST";
    const isApproved = appState.member?.status === "APPROVED";
    if (!isHost || !isApproved || !appState.room?.id) {
      clearTimer(hostPollerRef);
      return undefined;
    }

    if (hostPollerRef.current) {
      return undefined;
    }

    hostPollerRef.current = setInterval(() => {
      refreshHostStateRef.current().catch(() => {});
    }, 5000);

    return () => clearTimer(hostPollerRef);
  }, [appState.member?.role, appState.member?.status, appState.room?.id]);

  useEffect(() => {
    if (appState.member?.status !== "APPROVED" || !appState.room?.expires_at) {
      clearTimer(expiryTimerRef);
      return undefined;
    }
    clearTimer(expiryTimerRef);
    expiryTimerRef.current = setInterval(() => {
      updateAppStateRef.current((current) => ({
        ...current,
        uiTick: (current.uiTick || 0) + 1,
      }));
    }, 10000);
    return () => clearTimer(expiryTimerRef);
  }, [appState.member?.status, appState.room?.expires_at]);

  useEffect(
    () => () => {
      clearTimer(pendingPollerRef);
      clearTimer(hostPollerRef);
      clearTimer(expiryTimerRef);
    },
    [],
  );
}
