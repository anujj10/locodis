export default function StatusPill({ value }) {
  return <span className={`status-pill status-pill--${value.toLowerCase()}`}>{value}</span>;
}
