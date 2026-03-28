export default function Input({ label, hint, error, className = "", id, ...props }) {
  const inputID = id || props.name;

  return (
    <label className={["input-field", className].filter(Boolean).join(" ")}>
      {label && <span className="input-field__label">{label}</span>}
      <input className="input" id={inputID} {...props} />
      {hint && !error && <small className="input-field__hint">{hint}</small>}
      {error && <small className="input-field__error">{error}</small>}
    </label>
  );
}
