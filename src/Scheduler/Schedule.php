<?php

namespace App\Scheduler;

use Symfony\Component\Cache\Adapter\FilesystemAdapter;
use Symfony\Component\DependencyInjection\Attribute\Autowire;
use Symfony\Component\Scheduler\Attribute\AsSchedule;
use Symfony\Component\Scheduler\RecurringMessage;
use Symfony\Component\Scheduler\Schedule as SymfonySchedule;
use Symfony\Component\Scheduler\ScheduleProviderInterface;

/**
 * Read by the consumer (`messenger:consume async scheduler_default`). A letter
 * scheduled for the publication of a relevé is just a letter scheduled for
 * that time: one tick covers both.
 *
 * The daily tasks run at a fixed hour, and the schedule remembers what it last
 * ran, on the data volume. Until 2026-12-14 "every 1 day" counted from the
 * consumer's start, and the consumer starts again every hour (time limit):
 * the purge and the seal checks never came due. Ran once a day since, and a
 * run missed while the consumer was down is made up once, not once per day.
 */
#[AsSchedule]
final class Schedule implements ScheduleProviderInterface
{
    public function __construct(
        #[Autowire('%kernel.project_dir%/var/data/scheduler')] private readonly string $stateDir,
    ) {
    }

    public function getSchedule(): SymfonySchedule
    {
        $paris = new \DateTimeZone('Europe/Paris');

        return (new SymfonySchedule())
            ->add(RecurringMessage::every('1 minute', new SendDueNewsletters()))
            ->add(RecurringMessage::every('1 day', new PurgePendingSubscribers(), new \DateTimeImmutable('2026-12-14 04:10', $paris)))
            // Daily, but each relevé only when it is due: never checked, its
            // seal changed with a new image, or its last check is a week old.
            ->add(RecurringMessage::every('1 day', new VerifySeals(), new \DateTimeImmutable('2026-12-14 04:20', $paris)))
            ->stateful(new FilesystemAdapter('schedule', 0, $this->stateDir))
            ->processOnlyLastMissedRun(true);
    }
}
