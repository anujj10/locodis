import { useEffect, useRef, useState } from "react";
import Button from "./ui/Button";

export default function EventLog({ events, onDismiss }) {
  const [exitingKeys, setExitingKeys] = useState({});
  const timersRef = useRef(new Map());
  const eventsRef = useRef(events);

  useEffect(() => {
    eventsRef.current = events;
  }, [events]);

  useEffect(() => {
    const activeKeys = new Set(events.map(getEventKey));

    events.forEach((event, index) => {
      const key = getEventKey(event, index);
      if (timersRef.current.has(key)) {
        return;
      }

      const exitTimer = window.setTimeout(() => {
        setExitingKeys((current) => ({ ...current, [key]: true }));
      }, 700);

      const dismissTimer = window.setTimeout(() => {
        dismissByKey(key);
      }, 1000);

      timersRef.current.set(key, { exitTimer, dismissTimer });
    });

    timersRef.current.forEach((timers, key) => {
      if (activeKeys.has(key)) {
        return;
      }
      window.clearTimeout(timers.exitTimer);
      window.clearTimeout(timers.dismissTimer);
      timersRef.current.delete(key);
      setExitingKeys((current) => {
        if (!current[key]) {
          return current;
        }
        const next = { ...current };
        delete next[key];
        return next;
      });
    });
  }, [events, onDismiss]);

  useEffect(
    () => () => {
      timersRef.current.forEach((timers) => {
        window.clearTimeout(timers.exitTimer);
        window.clearTimeout(timers.dismissTimer);
      });
      timersRef.current.clear();
    },
    [],
  );

  function dismissByKey(key) {
    const eventIndex = eventsRef.current.findIndex((event, index) => getEventKey(event, index) === key);
    if (eventIndex >= 0) {
      onDismiss(eventIndex);
    }
  }

  function handleDismiss(index) {
    const event = eventsRef.current[index];
    if (!event) {
      return;
    }
    const key = getEventKey(event, index);
    const timers = timersRef.current.get(key);
    if (timers) {
      window.clearTimeout(timers.exitTimer);
      window.clearTimeout(timers.dismissTimer);
      timersRef.current.delete(key);
    }
    setExitingKeys((current) => ({ ...current, [key]: true }));
    window.setTimeout(() => dismissByKey(key), 220);
  }

  return (
    <div className="event-log">
      {events.map((event, index) => (
        <div className={`event-item ${exitingKeys[getEventKey(event, index)] ? "event-item--exiting" : ""}`} key={getEventKey(event, index)}>
          <div className="event-item__head">
            <strong>{event.type}</strong>
            <Button aria-label="Dismiss notification" className="event-item__close" onClick={() => handleDismiss(index)} type="button" variant="subtle">
              X
            </Button>
          </div>
          <p className="muted">{event.message}</p>
          <small className="muted">{new Date(event.timestamp).toLocaleTimeString()}</small>
        </div>
      ))}
    </div>
  );
}

function getEventKey(event, index) {
  return `${event.type}-${event.timestamp}-${index}`;
}
