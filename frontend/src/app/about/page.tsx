import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
    title: "About Notery",
    description: "Find and share original study notes on Notery.",
};

export default function AboutPage() {
    return (
        <main className="mx-auto max-w-3xl space-y-6 px-4 py-8 sm:px-6">
            <header className="space-y-3">
                <h1 className="text-3xl font-bold tracking-tight">About Notery</h1>
                <p className="max-w-2xl leading-relaxed text-muted-foreground">
                    Notery is a marketplace for study notes, lecture summaries, and other
                    learning materials. Explore communities by subject and find notes
                    that cover what you’re studying.
                </p>
            </header>

            <div className="grid gap-4 sm:grid-cols-2">
                <Card className="flex flex-col">
                    <CardHeader>
                        <CardTitle className="text-lg">Find notes</CardTitle>
                    </CardHeader>
                    <CardContent className="flex flex-1 flex-col items-start gap-4">
                        <p className="flex-1 text-sm leading-relaxed text-muted-foreground">
                            Read free PDFs right in Notery. Paid listings show a description
                            and any thumbnail the author added. Sign in to preview or buy a paid note.
                        </p>
                        <Button asChild>
                            <Link href="/communities">Browse communities</Link>
                        </Button>
                    </CardContent>
                </Card>
                <Card className="flex flex-col">
                    <CardHeader>
                        <CardTitle className="text-lg">Share your notes</CardTitle>
                    </CardHeader>
                    <CardContent className="flex flex-1 flex-col items-start gap-4">
                        <p className="flex-1 text-sm leading-relaxed text-muted-foreground">
                            Publish a PDF you created, choose a community, and decide
                            whether to share it for free or list it for sale.
                        </p>
                        <Button asChild variant="outline">
                            <Link href="/help#post-your-first-note">Posting guide</Link>
                        </Button>
                    </CardContent>
                </Card>
            </div>

            <nav aria-label="Notery resources" className="flex flex-wrap gap-4 text-sm">
                <Link href="/help" className="text-primary hover:underline">Help center</Link>
                <Link href="/terms" className="text-primary hover:underline">Terms of service</Link>
            </nav>
        </main>
    );
}
