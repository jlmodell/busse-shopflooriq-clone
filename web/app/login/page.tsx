import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { LoginEmailForm } from "@/components/login-email-form";

export default function LoginPage() {
  return (
    <main className="flex min-h-svh items-center justify-center p-6">
      <Card className="w-full max-w-md">
        <CardHeader>
          <CardTitle>
            <h1>Sign in</h1>
          </CardTitle>
          <CardDescription>
            Use your @busseinc.com email. We will send a 6-digit code.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <LoginEmailForm />
        </CardContent>
      </Card>
    </main>
  );
}
