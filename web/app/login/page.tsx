import { BusseLogo } from "@/components/busse-logo";
import { LoginEmailForm } from "@/components/login-email-form";
import { SiteChrome } from "@/components/site-chrome";

export default function LoginPage() {
  return (
    <SiteChrome current="/login">
      <div className="auth-wrap">
        <BusseLogo className="busse-logo auth-logo" width={160} height={48} />
        <p className="eyebrow" style={{ marginTop: 28 }}>
          Shop floor
        </p>
        <h1>Sign in</h1>
        <p className="lede">Hauppauge, New York · work email</p>
        <div className="auth-card">
          <LoginEmailForm />
          <p className="note" style={{ marginTop: 12 }}>
            Only @busseinc.com addresses can sign in. The code expires in 10
            minutes.
          </p>
        </div>
      </div>
    </SiteChrome>
  );
}
