import { create } from "zustand";

export function createInitialAppState() {
  return {
    currentView: "landing",
    room: null,
    member: null,
    sessionToken: "",
    uiTick: 0,
    files: [],
    events: [],
    share: null,
    previewFileId: "",
    dismissedExpiryAt: "",
    joinMessage: "Use the token from the host QR code.",
    joinMessageIsError: false,
    accessMessage: "Create or join a room to start.",
    connectionText: "Idle",
    pendingStatusText: "Waiting for approval...",
    uploadPickerText: "No file chosen",
    pendingRequests: [],
    members: [],
    syncing: false,
  };
}

export function createInitialJoinForm() {
  return { token: "" };
}

export function createInitialPreviewText() {
  return { status: "idle", content: "" };
}

function cloneAppState(state) {
  return {
    ...state,
    files: [...state.files],
    events: [...state.events],
    pendingRequests: [...state.pendingRequests],
    members: [...state.members],
    share: state.share ? { ...state.share } : null,
    room: state.room ? { ...state.room } : null,
    member: state.member ? { ...state.member } : null,
  };
}

function isSameValue(a, b) {
  if (Object.is(a, b)) {
    return true;
  }
  try {
    return JSON.stringify(a) === JSON.stringify(b);
  } catch {
    return false;
  }
}

export const initialAppState = createInitialAppState();

const useAppStoreBase = create((set, get) => ({
  appState: initialAppState,
  joinForm: createInitialJoinForm(),
  previewText: createInitialPreviewText(),
  messageDraft: "",
  messageContents: {},
  uploadJobs: [],
  updateAppState: (updater) =>
    {
      const current = get().appState;
      const next = typeof updater === "function" ? updater(current) : { ...current, ...updater };
      if (isSameValue(current, next)) {
        return;
      }
      set({ appState: cloneAppState(next) });
    },
  setJoinForm: (updater) =>
    {
      const current = get().joinForm;
      const next = typeof updater === "function" ? updater(current) : updater;
      if (isSameValue(current, next)) {
        return;
      }
      set({ joinForm: next });
    },
  setPreviewText: (updater) =>
    {
      const current = get().previewText;
      const next = typeof updater === "function" ? updater(current) : updater;
      if (isSameValue(current, next)) {
        return;
      }
      set({ previewText: next });
    },
  setMessageDraft: (messageDraft) => {
    if (isSameValue(get().messageDraft, messageDraft)) {
      return;
    }
    set({ messageDraft });
  },
  setMessageContents: (updater) =>
    {
      const current = get().messageContents;
      const next = typeof updater === "function" ? updater(current) : updater;
      if (isSameValue(current, next)) {
        return;
      }
      set({ messageContents: next });
    },
  setUploadJobs: (updater) =>
    {
      const current = get().uploadJobs;
      const next = typeof updater === "function" ? updater(current) : updater;
      if (isSameValue(current, next)) {
        return;
      }
      set({ uploadJobs: next });
    },
  resetSession: () =>
    set({
      appState: createInitialAppState(),
      joinForm: createInitialJoinForm(),
      previewText: createInitialPreviewText(),
      messageDraft: "",
      messageContents: {},
      uploadJobs: [],
    }),
}));

export default function useAppStore(selector) {
  if (typeof selector === "function") {
    return useAppStoreBase(selector);
  }
  const store = useAppStoreBase();
  const state = {
    appState: store.appState,
    joinForm: store.joinForm,
    previewText: store.previewText,
    messageDraft: store.messageDraft,
    messageContents: store.messageContents,
    uploadJobs: store.uploadJobs,
  };
  const actions = {
    updateAppState: store.updateAppState,
    setJoinForm: store.setJoinForm,
    setPreviewText: store.setPreviewText,
    setMessageDraft: store.setMessageDraft,
    setMessageContents: store.setMessageContents,
    setUploadJobs: store.setUploadJobs,
    resetSession: store.resetSession,
  };
  return { state, actions };
}
