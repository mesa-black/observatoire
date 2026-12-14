<?php

namespace App\Newsletter;

use Psr\Clock\ClockInterface;
use Symfony\Component\DependencyInjection\Attribute\Autowire;

/**
 * When the sign-up form was shown, signed with APP_SECRET and posted back with
 * it. A person reads the paragraph and types an address; a robot posts within
 * the second, or posts again and again a form it fetched once. Neither gets a
 * confirmation mail: from 7 to 11 December 2026, robots used the form to send
 * ours to some 230 strangers, past the hidden field.
 *
 * No cookie and no session, like the rest of the reader's side: the stamp
 * travels in the form itself.
 */
final readonly class FormStamp
{
    /** Faster than this, nobody has read the form. */
    public const int MIN_SECONDS = 3;
    /** Older than this, the page was fetched once and the form replayed. */
    public const int MAX_SECONDS = 86400;

    public function __construct(
        #[Autowire('%env(APP_SECRET)%')] private string $secret,
        private ClockInterface $clock,
    ) {
    }

    public function issue(?\DateTimeImmutable $at = null): string
    {
        $time = ($at ?? $this->clock->now())->getTimestamp();

        return $time.'.'.$this->sign($time);
    }

    public function isHuman(string $stamp): bool
    {
        if (1 !== preg_match('/^(\d{1,12})\.([0-9a-f]{16})$/', $stamp, $m) || !hash_equals($this->sign((int) $m[1]), $m[2])) {
            return false;
        }
        $age = $this->clock->now()->getTimestamp() - (int) $m[1];

        return $age >= self::MIN_SECONDS && $age <= self::MAX_SECONDS;
    }

    private function sign(int $time): string
    {
        return substr(hash_hmac('sha256', 'lettre:'.$time, $this->secret), 0, 16);
    }
}
