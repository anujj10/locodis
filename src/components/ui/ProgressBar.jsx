export default function ProgressBar({ progress }) {
  const clamped = Math.max(0, Math.min(100, progress * 100));
  return (
    <div className="progress-bar">
      <span className="progress-bar__fill" style={{ "--progress-width": `${clamped}%` }} />
    </div>
  );
}
