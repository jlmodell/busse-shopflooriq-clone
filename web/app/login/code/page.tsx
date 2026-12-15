import { BusseLogo } from "@/components/busse-logo";
import { LoginCodeForm } from "@/components/login-code-form";
import { SiteChrome } from "@/components/site-chrome";

export default function LoginCodePage() {
  return (
    <SiteChrome current="/login">
      <div className="auth-wrap">
        <BusseLogo className="busse-logo auth-logo" width={160} height={48} />
        <p className="eyebrow" style={{ marginTop: 28 }}>
          Shop floor
        </p>
        <h1>Enter the code</h1>
        <p className="lede">Six digits. It expires in 10 minutes.</p>
        <div className="auth-card">
          <LoginCodeForm />
        </div>
      </div>
    </SiteChrome>
  );
}
