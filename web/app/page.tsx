import Link from "next/link";

export default function LandingPage() {
  return (
    <div className="landing-page">
      <header className="landing-header">
        <nav className="landing-nav" aria-label="Primary">
          <Link className="auth-brand" href="/">
            <span className="brand-name">MyCasa</span>
            <span className="brand-pro">Pro</span>
          </Link>
          <div className="landing-nav-links">
            <Link className="text-link" href="/contractor">For contractors</Link>
            <Link className="small-primary-button" href="/homeowner">Open your home</Link>
          </div>
        </nav>
      </header>

      <main>
        <section className="landing-hero">
          <div className="landing-copy">
            <p className="kicker">A private record for the life of your home</p>
            <h1>
              Your home,<br />
              <span>properly cared for.</span>
            </h1>
            <p>
              Keep repairs, private contractor estimates, confirmed visits, rooms, systems, manuals, and payment history attached to the home they belong to.
            </p>
            <div className="landing-actions">
              <Link className="primary-button" href="/homeowner">Set up my home</Link>
              <Link className="secondary-button" href="/contractor">Open contractor desk</Link>
            </div>
          </div>

          <aside className="landing-register" aria-label="What MyCasaPro keeps organized">
            <p className="register-label">The home register</p>
            <ul>
              <li>
                <div>
                  <strong>Private repair links</strong>
                  <p>Invite any contractor to price a job without an account. Your street address stays hidden until you award the work.</p>
                </div>
              </li>
              <li>
                <div>
                  <strong>Home Passport</strong>
                  <p>Rooms, equipment serial numbers, warranty dates, owner manuals, and your trusted Home Team stay separated per property.</p>
                </div>
              </li>
              <li>
                <div>
                  <strong>Written scope and payment trail</strong>
                  <p>Line-item estimates, signed change orders, confirmed visit windows, completion photos, invoices, and recorded payments live on one shared timeline.</p>
                </div>
              </li>
            </ul>
            <p className="register-note">No sample jobs. No invented home. Your record begins when you add your address.</p>
          </aside>
        </section>
      </main>

      <footer className="landing-trust">
        <span>Private until you award the job</span>
        <span>Separate records for each property</span>
        <span>Clear from estimate to receipt</span>
      </footer>
    </div>
  );
}
