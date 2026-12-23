import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
    title: "Help | Notery",
    description: "Learn how to post your first note, access purchases, and set up payouts.",
};

const questions = [
    {
        question: "How does Notery work?",
        answer: (
            <p>
                Search for a topic or browse <Link href="/communities" className="text-primary underline">Communities</Link>.
                Anyone can read free PDFs and browse note discussions. Paid listings
                include a description and a thumbnail when available. Sign in to join
                a discussion, preview a paid note, or buy it.
            </p>
        ),
    },
    {
        question: "Why is my note pending?",
        answer: (
            <p>
                A pending note is waiting for a community admin to review it. You can
                check its status under <Link href="/profile" className="text-primary underline">Profile</Link> → Posts.
                Some communities automatically approve free notes after the PDF is uploaded.
            </p>
        ),
    },
    {
        question: "Where can I find notes I’ve bought?",
        answer: (
            <p>
                Sign in to the account you used to buy the note and open{" "}
                <Link href="/purchases" className="text-primary underline">My Notes</Link> → Purchased.
                Select the note to open its full PDF in Notery.
            </p>
        ),
    },
    {
        question: "How do I receive money from note sales?",
        answer: (
            <p>
                Open <Link href="/profile" className="text-primary underline">Profile</Link> → Settings → Payout Setup
                and select Connect Stripe. Complete the setup with Stripe, then return
                to your profile and check that it says Payouts enabled before selling notes.
            </p>
        ),
    },
    {
        question: "I didn’t get a verification email. What should I do?",
        answer: (
            <p>
                Check your spam folder first. If the email hasn’t arrived, open{" "}
                <Link href="/profile" className="text-primary underline">Profile</Link> and use the resend
                button in the email verification notice.
            </p>
        ),
    },
    {
        question: "How do I report a problem?",
        answer: (
            <p>
                Use Report Bug in the sidebar when signed in, or email{" "}
                <a href="mailto:support@notery.app" className="text-primary underline">support@notery.app</a>.
                Include the page or note link and describe what happened.
            </p>
        ),
    },
];

export default function HelpPage() {
    return (
        <main className="mx-auto max-w-3xl space-y-8 px-4 py-8 sm:px-6">
            <header className="space-y-2">
                <h1 className="text-3xl font-bold tracking-tight">Help center</h1>
                <p className="text-muted-foreground">Get started with browsing, posting, and buying notes.</p>
            </header>

            <section id="post-your-first-note" aria-labelledby="first-note-heading" className="scroll-mt-16">
                <Card className="space-y-4 p-4 sm:p-6">
                    <h2 id="first-note-heading" className="text-xl font-semibold">Post your first note</h2>
                    <ol className="list-decimal space-y-2 pl-5 text-sm leading-relaxed text-muted-foreground">
                        <li>Create an account and verify your email.</li>
                        <li>Open Create Note and enter a title and a description of the topics covered.</li>
                        <li>Choose a community or enter a new name. Set a price in USD, or enter $0 to make it free.</li>
                        <li>Upload your original PDF, up to 50 MB. You can also add a thumbnail up to 5 MB.</li>
                        <li>Select Submit Note. You can track its status under Profile → Posts.</li>
                    </ol>
                    <Button asChild>
                        <Link href="/submit">Create Note</Link>
                    </Button>
                </Card>
            </section>

            <section aria-labelledby="questions-heading" className="space-y-3">
                <h2 id="questions-heading" className="text-xl font-semibold">Common questions</h2>
                <Card className="divide-y divide-border">
                    {questions.map(({ question, answer }) => (
                        <details key={question} className="px-4 sm:px-6">
                            <summary className="cursor-pointer rounded py-3 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
                                {question}
                            </summary>
                            <div className="pb-4 pl-4 text-sm leading-relaxed text-muted-foreground">
                                {answer}
                            </div>
                        </details>
                    ))}
                </Card>
            </section>
        </main>
    );
}
