import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { LoginCodeForm } from "@/components/login-code-form";

export default function LoginCodePage() {
  return (
    <main className="flex min-h-svh items-center justify-center p-6">
      <Card className="w-full max-w-md">
        <CardHeader>
          <CardTitle>
            <h1>Enter code</h1>
          </CardTitle>
          <CardDescription>
            If that address can sign in, a 6-digit code is on its way. It expires
            in 10 minutes.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <LoginCodeForm />
        </CardContent>
      </Card>
    </main>
  );
}
