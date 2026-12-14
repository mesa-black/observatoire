<?php

namespace App\Tests\Scheduler;

use App\Scheduler\PurgePendingSubscribers;
use App\Scheduler\Schedule;
use App\Scheduler\VerifySeals;
use PHPUnit\Framework\TestCase;
use Symfony\Component\Scheduler\Generator\MessageContext;

/**
 * The daily tasks come due at a fixed hour, whenever the consumer started. Until
 * 2026-12-14 "every 1 day" counted from the start, the consumer restarts every
 * hour, and neither the purge nor the seal checks ever ran.
 */
final class ScheduleTest extends TestCase
{
    public function testTheDailyTasksComeDueAtAFixedHourWhateverTheStart(): void
    {
        $schedule = (new Schedule(sys_get_temp_dir().'/observatoire-schedule-test'))->getSchedule();
        $paris = new \DateTimeZone('Europe/Paris');
        $expected = [PurgePendingSubscribers::class => '04:10', VerifySeals::class => '04:20'];

        foreach (['2027-01-05 09:37:12', '2027-01-05 23:59:59', '2027-06-30 04:15:00'] as $start) {
            $now = new \DateTimeImmutable($start, $paris);
            foreach ($schedule->getRecurringMessages() as $recurring) {
                $messages = [...$recurring->getMessages(new MessageContext('', '', $recurring->getTrigger(), $now))];
                $class = $messages[0]::class;
                if (!isset($expected[$class])) {
                    continue;
                }
                $next = $recurring->getTrigger()->getNextRunDate($now)?->setTimezone($paris);
                $this->assertNotNull($next);
                $this->assertSame($expected[$class], $next->format('H:i'), $class.' from '.$start);
                $this->assertLessThanOrEqual(86400, $next->getTimestamp() - $now->getTimestamp());
            }
        }
    }
}
