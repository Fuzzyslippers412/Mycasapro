import type { Metadata } from "next";
import { AuthGate } from "@/components/auth-context";
import { ProjectClaimView } from "@/components/project-claim";

export const metadata: Metadata = { title: "Add a project | MyCasaPro", referrer: "no-referrer" };

export default function ProjectClaimPage() {
  return (
    <AuthGate requiredRole="contractor">
      <ProjectClaimView />
    </AuthGate>
  );
}
