import { useCallback, useEffect, useRef } from "react";

const SESSION_KEY = "locodis.session";

export default function useRoomSession({
  appState,
  joinForm,
  stateRef,
  updateAppState,
  setJoinForm,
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
}) {
  const restoreAttemptedRef = useRef(false);
  const autoJoinAttemptedRef = useRef(false);

  const persistSession = useCallback((next) => {
    localStorage.setItem(
      SESSION_KEY,
      JSON.stringify({
        room: next.room,
        member: next.member,
        sessionToken: next.sessionToken,
        share: next.share,
      }),
    );
  }, []);

  const applySessionPayload = useCallback(
    (payload) => {
      updateAppState((current) => {
        const next = {
          ...current,
          room: payload.room,
          member: payload.member,
        share: payload.share ? { ...current.share, ...payload.share } : current.share,
        };
        persistSession(next);
        return next;
      });
    },
    [persistSession, updateAppState],
  );

  const createRoom = useCallback(async () => {
    try {
      setNotice("Creating room...");
      const payload = await request("/api/v1/rooms", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ host_key: getHostKey() }),
      });
      const next = {
        ...stateRef.current,
        room: payload.room,
        member: payload.member,
        sessionToken: payload.session_token,
        share: payload.share || null,
        currentView: "room",
        accessMessage: "Room created. Share the link and current token with guests.",
      };
      updateAppState(next);
      persistSession(next);
      await refreshHostState(payload);
      await fetchFiles(payload.room, payload.session_token, payload.member);
      connectWS(payload.ws_url);
    } catch (error) {
      setNotice(error.message);
    }
  }, [connectWS, fetchFiles, getHostKey, persistSession, refreshHostState, request, setNotice, stateRef, updateAppState]);

  const join = useCallback(
    async (source) => {
      if (source && typeof source !== "string") {
        source.preventDefault?.();
      }
      try {
        const token = typeof source === "string" ? source.trim() : joinForm.token.trim();
        if (!token) {
          setJoinMessage("Paste the room token first.", true);
          return;
        }
        setJoinMessage("Sending request...");
        const payload = await request("/api/v1/rooms/join", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            token,
            client_id: getOrCreateClientID(),
            label: getGuestLabel(),
          }),
        });
        const next = {
          ...stateRef.current,
          room: payload.room,
          member: payload.member,
          sessionToken: payload.session_token,
          share: null,
          currentView: "pending",
          pendingStatusText: "Waiting for approval...",
        };
        updateAppState(next);
        persistSession(next);
        replaceURLParam("session", payload.session_token);
        setJoinMessage("Waiting for the host to approve you.");
        connectWS(`/api/v1/ws?session=${encodeURIComponent(payload.session_token)}`);
      } catch (error) {
        setJoinMessage(error.message, true);
      }
    },
    [connectWS, getGuestLabel, joinForm.token, persistSession, request, setJoinMessage, stateRef, updateAppState],
  );

  const clearSession = useCallback(() => {
    const state = stateRef.current;
    if (state.member?.role === "HOST" && state.member?.status === "APPROVED" && state.room?.id) {
      request(`/api/v1/rooms/${state.room.id}`, {
        method: "DELETE",
        headers: authHeaders(),
      }).catch(() => {});
    }
    resetLocalSession();
  }, [authHeaders, request, resetLocalSession, stateRef]);

  const restoreSession = useCallback(async (overrideToken) => {
    const token = overrideToken || stateRef.current.sessionToken;
    if (!token) {
      setJoinMessage("No saved session found.", true);
      return;
    }
    updateAppState((current) => ({ ...current, syncing: true }));
    try {
      const payload = await request("/api/v1/session", {
        headers: { Authorization: `Bearer ${token}` },
      });
      applySessionPayload(payload);
      if (payload.member?.status === "APPROVED") {
        updateAppState((current) => ({ ...current, currentView: "room" }));
        await refreshApprovedState(token);
      } else {
        updateAppState((current) => ({ ...current, currentView: "pending" }));
        connectWS(`/api/v1/ws?session=${encodeURIComponent(token)}`);
      }
    } catch (error) {
      clearSession();
      setJoinMessage(error.message, true);
    } finally {
      updateAppState((current) => ({ ...current, syncing: false }));
    }
  }, [
    applySessionPayload,
    authHeaders,
    clearSession,
    connectWS,
    refreshApprovedState,
    request,
    setJoinMessage,
    stateRef,
    updateAppState,
  ]);

  const syncRoomState = useCallback(async () => {
    if (stateRef.current.sessionToken && stateRef.current.member?.status === "APPROVED") {
      updateAppState((current) => ({ ...current, syncing: true }));
      try {
        await refreshApprovedState();
        setNotice("Room synced.");
      } catch (error) {
        setNotice(error.message);
      } finally {
        updateAppState((current) => ({ ...current, syncing: false }));
      }
      return;
    }
    await restoreSession();
  }, [refreshApprovedState, restoreSession, setNotice, stateRef, updateAppState]);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const session = params.get("session");
    const token = params.get("token");
    if (session) {
      if (stateRef.current.sessionToken !== session) {
        updateAppState((current) => ({ ...current, sessionToken: session }));
      }
      if (!restoreAttemptedRef.current) {
        restoreAttemptedRef.current = true;
        restoreSession(session).catch(() => {
          resetLocalSession();
        });
      }
      return;
    }
    if (token) {
      if (joinForm.token !== token) {
        setJoinForm((current) => ({ ...current, token }));
      }
      if (!stateRef.current.sessionToken) {
        updateAppState((current) => (current.currentView === "join" ? current : { ...current, currentView: "join" }));
      }
      if (!autoJoinAttemptedRef.current && !stateRef.current.sessionToken) {
        autoJoinAttemptedRef.current = true;
        join(token);
      }
    }
  }, [join, joinForm.token, refreshApprovedState, resetLocalSession, restoreSession, setJoinForm, stateRef, updateAppState]);

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    if (params.get("token") || params.get("session")) {
      return;
    }
    const raw = localStorage.getItem(SESSION_KEY);
    if (!raw) {
      return;
    }
    try {
      const saved = JSON.parse(raw);
      updateAppState((current) => ({
        ...current,
        room: saved.room || null,
        member: saved.member || null,
        sessionToken: saved.sessionToken || "",
        share: saved.share || null,
        currentView:
          saved.member?.status === "APPROVED"
            ? "room"
            : saved.member?.status === "PENDING"
              ? "pending"
              : current.currentView,
      }));
    } catch {
      localStorage.removeItem(SESSION_KEY);
    }
  }, [updateAppState]);

  useEffect(() => {
    if (!restoreAttemptedRef.current && appState.sessionToken) {
      restoreAttemptedRef.current = true;
      restoreSession(appState.sessionToken).catch(() => {
        resetLocalSession();
      });
    }
  }, [appState.sessionToken, resetLocalSession, restoreSession]);

  return {
    applySessionPayload,
    clearSession,
    createRoom,
    join,
    restoreSession,
    syncRoomState,
  };
}

function getOrCreateClientID() {
  const storageKey = "locodis.client";
  let clientID = localStorage.getItem(storageKey);
  if (!clientID) {
    clientID = safeRandomID();
    localStorage.setItem(storageKey, clientID);
  }
  return clientID;
}

function getGuestLabel() {
  const platform = navigator.userAgentData?.platform || navigator.platform || "Browser";
  return `${platform} device`;
}

function safeRandomID() {
  if (window.crypto?.getRandomValues) {
    const values = new Uint8Array(8);
    window.crypto.getRandomValues(values);
    return Array.from(values, (value) => value.toString(16).padStart(2, "0")).join("");
  }
  return `client-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function replaceURLParam(key, value) {
  const url = new URL(window.location.href);
  url.searchParams.delete("token");
  if (value) {
    url.searchParams.set(key, value);
  } else {
    url.searchParams.delete(key);
  }
  window.history.replaceState({}, "", url);
}
