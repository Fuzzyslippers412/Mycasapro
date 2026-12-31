import Link from "next/link";

type EmptyStateProps = {
  title: string;
  body: string;
  cta?: string;
  ctaHref?: string;
};

export function EmptyState({ title, body, cta, ctaHref }: EmptyStateProps) {
  return (
    <div className="empty-state">
      <h3>{title}</h3>
      <p>{body}</p>
      {cta && ctaHref ? <Link className="inline-cta" href={ctaHref}>{cta}</Link> : cta ? <span className="inline-cta">{cta}</span> : null}
    </div>
  );
}
