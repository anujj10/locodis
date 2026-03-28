export default function Button({ as: Component = "button", variant = "primary", size = "md", className = "", children, ...props }) {
  const classes = [
    "button",
    variant && `button--${variant}`,
    size && `button--${size}`,
    className,
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <Component className={classes} {...props}>
      {children}
    </Component>
  );
}
